package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalStorageCRUDAndAtomicWrite(t *testing.T) {
	store, err := NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("init storage: %v", err)
	}
	for _, dir := range []string{store.Root(), store.SignaturesDir(), store.TempDir()} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if info.Mode().Perm() != 0o750 {
			t.Fatalf("izin folder %s = %o, ingin 750", dir, info.Mode().Perm())
		}
	}
	ctx := context.Background()
	key := "signatures/2026/12/abc.png"
	data := []byte("png-binary-payload")
	if err := store.Put(ctx, key, data, "image/png"); err != nil {
		t.Fatalf("put: %v", err)
	}
	exists, err := store.Exists(ctx, key)
	if err != nil || !exists {
		t.Fatalf("exists = %v err=%v", exists, err)
	}
	got, err := store.Get(ctx, key)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("get = %q err=%v", got, err)
	}
	full := filepath.Join(store.Root(), filepath.FromSlash(key))
	info, err := os.Stat(full)
	if err != nil {
		t.Fatalf("stat object: %v", err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("izin berkas = %o, ingin 640", info.Mode().Perm())
	}
	entries, err := os.ReadDir(store.TempDir())
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("file sementara tersisa setelah rename: %v", entries)
	}
	// Overwrite atomically.
	if err := store.Put(ctx, key, []byte("v2"), "image/png"); err != nil {
		t.Fatalf("put overwrite: %v", err)
	}
	got, _ = store.Get(ctx, key)
	if string(got) != "v2" {
		t.Fatalf("overwrite get = %q", got)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	exists, err = store.Exists(ctx, key)
	if err != nil || exists {
		t.Fatalf("exists setelah delete = %v err=%v", exists, err)
	}
	if _, err := store.Get(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get setelah delete harus ErrNotFound, dapat %v", err)
	}
	// Deleting a missing key is idempotent.
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("delete missing: %v", err)
	}
}

func TestLocalStorageRejectsTraversalAndSymlink(t *testing.T) {
	store, err := NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("init storage: %v", err)
	}
	ctx := context.Background()
	badKeys := []string{
		"", "../evil.png", "/etc/passwd", "signatures/../../evil.png",
		"signatures/./x.png", "signatures//x.png", "signatures\\x.png",
		"signatures/x.png\x00", " signatures/x.png", "signatures/x.png ",
	}
	for _, key := range badKeys {
		if err := store.Put(ctx, key, []byte("x"), "image/png"); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Put(%q) harus ErrInvalidKey, dapat %v", key, err)
		}
		if _, err := store.Get(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Get(%q) harus ErrInvalidKey, dapat %v", key, err)
		}
		if err := store.Delete(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Delete(%q) harus ErrInvalidKey, dapat %v", key, err)
		}
		if _, err := store.Exists(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Exists(%q) harus ErrInvalidKey, dapat %v", key, err)
		}
	}

	outside := t.TempDir()
	linkPath := filepath.Join(store.SignaturesDir(), "2026")
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "signatures/2026/escape.png", []byte("x"), "image/png"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Put lewat symlink harus ErrInvalidKey, dapat %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "escape.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("berkas tidak boleh tertulis di luar root: %v", err)
	}
}

func TestNewFromEnvFailFastDriver(t *testing.T) {
	t.Setenv("STORAGE_DRIVER", "s3")
	if _, err := NewFromEnv(); !errors.Is(err, ErrUnsupportedDriver) {
		t.Fatalf("driver tidak didukung harus ErrUnsupportedDriver, dapat %v", err)
	}
	t.Setenv("STORAGE_DRIVER", "local")
	root := t.TempDir()
	t.Setenv("STORAGE_LOCAL_ROOT", root)
	store, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv local: %v", err)
	}
	if _, ok := store.(*LocalStorage); !ok {
		t.Fatalf("tipe store = %T", store)
	}
}

func TestCleanupOrphansDryRunApplyAndAgeGuard(t *testing.T) {
	store, err := NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("init storage: %v", err)
	}
	ctx := context.Background()
	referencedKey := "signatures/2025/01/referenced.png"
	oldOrphanKey := "signatures/2025/01/old-orphan.png"
	freshOrphanKey := "signatures/2025/01/fresh-orphan.png"
	for _, key := range []string{referencedKey, oldOrphanKey, freshOrphanKey} {
		if err := store.Put(ctx, key, []byte("data-"+key), "image/png"); err != nil {
			t.Fatalf("put %s: %v", key, err)
		}
	}
	now := time.Now()
	oldTime := now.Add(-48 * time.Hour)
	for _, key := range []string{referencedKey, oldOrphanKey} {
		full := filepath.Join(store.Root(), filepath.FromSlash(key))
		if err := os.Chtimes(full, oldTime, oldTime); err != nil {
			t.Fatalf("chtimes %s: %v", key, err)
		}
	}
	refs := map[string]struct{}{referencedKey: {}}

	var dryOut bytes.Buffer
	dry, err := CleanupOrphans(ctx, store, refs, 24*time.Hour, false, now, &dryOut)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if !dry.DryRun || dry.Scanned != 3 || dry.Referenced != 1 || dry.TooYoung != 1 || len(dry.Candidates) != 1 || dry.Candidates[0].Key != oldOrphanKey {
		t.Fatalf("hasil dry-run tidak sesuai: %+v", dry)
	}
	if !strings.Contains(dryOut.String(), "mode=DRY_RUN") || len(dry.Deleted) != 0 {
		t.Fatalf("output dry-run tidak sesuai: %s", dryOut.String())
	}
	for _, key := range []string{referencedKey, oldOrphanKey, freshOrphanKey} {
		if ok, _ := store.Exists(ctx, key); !ok {
			t.Fatalf("dry-run tidak boleh menghapus %s", key)
		}
	}

	var applyOut bytes.Buffer
	applied, err := CleanupOrphans(ctx, store, refs, 24*time.Hour, true, now, &applyOut)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if applied.DryRun || len(applied.Deleted) != 1 || applied.Deleted[0] != oldOrphanKey || applied.DeletedBytes != int64(len("data-"+oldOrphanKey)) {
		t.Fatalf("hasil apply tidak sesuai: %+v", applied)
	}
	if !strings.Contains(applyOut.String(), "mode=APPLY") {
		t.Fatalf("output apply tidak sesuai: %s", applyOut.String())
	}
	if ok, _ := store.Exists(ctx, oldOrphanKey); ok {
		t.Fatal("orphan lama seharusnya terhapus")
	}
	for _, key := range []string{referencedKey, freshOrphanKey} {
		if ok, _ := store.Exists(ctx, key); !ok {
			t.Fatalf("apply tidak boleh menghapus %s", key)
		}
	}
}
