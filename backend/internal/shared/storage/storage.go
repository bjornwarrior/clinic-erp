package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ObjectStorage is the minimal private binary storage contract used by
// document signatures. Implementations must never expose stored objects via
// public static file servers.
type ObjectStorage interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

var (
	// ErrInvalidKey is returned when a storage key is not a clean relative path
	// or would escape the configured storage root.
	ErrInvalidKey = errors.New("kunci penyimpanan tidak valid")
	// ErrNotFound is returned when an object does not exist.
	ErrNotFound = errors.New("berkas tidak ditemukan")
	// ErrUnsupportedDriver is returned for storage drivers other than local.
	ErrUnsupportedDriver = errors.New("driver penyimpanan tidak didukung")
)

// LocalStorage stores objects under a private root directory using atomic
// temp-file writes. It is safe against path traversal and symlink escapes.
type LocalStorage struct {
	root string
}

// NewLocalStorage initializes the local object storage directories
// (signatures/ and temp/) with 0750 permissions.
func NewLocalStorage(root string) (*LocalStorage, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("STORAGE_LOCAL_ROOT wajib diisi")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}
	for _, dir := range []string{abs, filepath.Join(abs, "signatures"), filepath.Join(abs, "temp")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("siapkan folder penyimpanan %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o750); err != nil {
			return nil, fmt.Errorf("atur izin folder penyimpanan %s: %w", dir, err)
		}
	}
	realRoot, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("validasi root penyimpanan: %w", err)
	}
	return &LocalStorage{root: realRoot}, nil
}

// NewFromEnv constructs the configured ObjectStorage using STORAGE_DRIVER
// (default local) and STORAGE_LOCAL_ROOT (default /var/lib/erp/storage). Any
// driver other than local fails fast instead of silently falling back.
func NewFromEnv() (ObjectStorage, error) {
	driver := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if driver == "" {
		driver = "local"
	}
	if driver != "local" {
		return nil, fmt.Errorf("%w: STORAGE_DRIVER=%q (hanya 'local' yang tersedia)", ErrUnsupportedDriver, driver)
	}
	root := strings.TrimSpace(os.Getenv("STORAGE_LOCAL_ROOT"))
	if root == "" {
		root = "/var/lib/erp/storage"
	}
	return NewLocalStorage(root)
}

// Root returns the absolute, symlink-resolved storage root directory.
func (s *LocalStorage) Root() string { return s.root }

// SignaturesDir returns the private signatures directory.
func (s *LocalStorage) SignaturesDir() string { return filepath.Join(s.root, "signatures") }

// TempDir returns the staging directory used for atomic writes.
func (s *LocalStorage) TempDir() string { return filepath.Join(s.root, "temp") }

// ValidateKey ensures a key is a clean relative slash path without traversal,
// null bytes, backslashes, or empty segments.
func ValidateKey(key string) error {
	if key == "" || len(key) > 255 {
		return fmt.Errorf("%w: panjang kunci tidak valid", ErrInvalidKey)
	}
	if strings.TrimSpace(key) != key {
		return fmt.Errorf("%w: kunci tidak boleh memiliki spasi di tepi", ErrInvalidKey)
	}
	if strings.ContainsRune(key, 0) {
		return fmt.Errorf("%w: kunci mengandung null byte", ErrInvalidKey)
	}
	if strings.Contains(key, "\\") {
		return fmt.Errorf("%w: kunci mengandung backslash", ErrInvalidKey)
	}
	if path.IsAbs(key) || strings.HasPrefix(key, "/") {
		return fmt.Errorf("%w: kunci harus relatif", ErrInvalidKey)
	}
	if path.Clean(key) != key {
		return fmt.Errorf("%w: kunci harus berbentuk kanonik", ErrInvalidKey)
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: segmen kunci tidak diizinkan", ErrInvalidKey)
		}
	}
	return nil
}

// resolve validates a key, joins it under the storage root, verifies the final
// path stays inside the root, and rejects any symlink along the existing path.
func (s *LocalStorage) resolve(key string) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	full := filepath.Join(s.root, filepath.FromSlash(key))
	rel, err := filepath.Rel(s.root, full)
	if err != nil {
		return "", fmt.Errorf("%w: path di luar root", ErrInvalidKey)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: path di luar root", ErrInvalidKey)
	}
	cur := s.root
	for _, seg := range strings.Split(key, "/") {
		cur = filepath.Join(cur, seg)
		info, lerr := os.Lstat(cur)
		if errors.Is(lerr, os.ErrNotExist) {
			break
		}
		if lerr != nil {
			return "", fmt.Errorf("periksa komponen path penyimpanan: %w", lerr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: symlink tidak diizinkan di dalam storage", ErrInvalidKey)
		}
	}
	return full, nil
}

func (s *LocalStorage) ensureParent(key string) (string, error) {
	full, err := s.resolve(key)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(full)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return "", fmt.Errorf("siapkan folder penyimpanan: %w", err)
	}
	if err := os.Chmod(parent, 0o750); err != nil {
		return "", fmt.Errorf("atur izin folder penyimpanan: %w", err)
	}
	// Re-run symlink validation after directory creation to avoid following a
	// symlink created by another process between checks.
	if _, err := s.resolve(key); err != nil {
		return "", err
	}
	return full, nil
}

// Put writes an object atomically: data is staged in temp/ (mode 0640),
// synced, closed, and renamed into its final private path.
func (s *LocalStorage) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_ = contentType // metadata is derived from validated bytes by the service
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := s.ensureParent(key)
	if err != nil {
		return err
	}
	tempDir := s.TempDir()
	if info, err := os.Lstat(tempDir); err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		if err != nil {
			return fmt.Errorf("folder sementara penyimpanan tidak tersedia: %w", err)
		}
		return fmt.Errorf("%w: folder temp tidak valid", ErrInvalidKey)
	}
	tmp, err := os.CreateTemp(tempDir, "sig-*.tmp")
	if err != nil {
		return fmt.Errorf("buat berkas sementara: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o640); err != nil {
		return fmt.Errorf("atur izin berkas sementara: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("tulis berkas sementara: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sinkronisasi berkas sementara: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("tutup berkas sementara: %w", err)
	}
	// Re-validate destination parent right before rename.
	if _, err := s.resolve(key); err != nil {
		return err
	}
	if err := os.Rename(tmpName, full); err != nil {
		return fmt.Errorf("pindahkan berkas ke penyimpanan privat: %w", err)
	}
	committed = true
	return nil
}

// Get reads an object from private storage.
func (s *LocalStorage) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	full, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("akses berkas penyimpanan: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: berkas tidak aman", ErrInvalidKey)
	}
	data, err := os.ReadFile(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("baca berkas penyimpanan: %w", err)
	}
	return data, nil
}

// Delete removes an object; missing files are treated as already deleted.
func (s *LocalStorage) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("hapus berkas penyimpanan: %w", err)
	}
	return nil
}

// Exists reports whether an object exists as a regular file.
func (s *LocalStorage) Exists(ctx context.Context, key string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	full, err := s.resolve(key)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(full)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("periksa berkas penyimpanan: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("%w: symlink tidak diizinkan", ErrInvalidKey)
	}
	return info.Mode().IsRegular(), nil
}
