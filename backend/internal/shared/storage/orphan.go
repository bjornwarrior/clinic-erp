package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// OrphanCandidate is one unreferenced signature file on disk.
type OrphanCandidate struct {
	Key     string
	Size    int64
	ModTime time.Time
}

// OrphanCleanupResult summarizes a dry-run or apply cleanup pass.
type OrphanCleanupResult struct {
	DryRun       bool
	Scanned      int
	Referenced   int
	TooYoung     int
	Candidates   []OrphanCandidate
	Deleted      []string
	TotalBytes   int64
	DeletedBytes int64
}

// CleanupOrphans reconciles files under <root>/signatures against the set of
// database-referenced signature_image_key values. Files still referenced are
// never deleted. Without apply=true it only reports candidates. Only files
// older than minAge are eligible for deletion.
func CleanupOrphans(
	ctx context.Context,
	store *LocalStorage,
	referenced map[string]struct{},
	minAge time.Duration,
	apply bool,
	now time.Time,
	out io.Writer,
) (*OrphanCleanupResult, error) {
	if store == nil {
		return nil, errors.New("penyimpanan belum dikonfigurasi")
	}
	if minAge < 0 {
		return nil, errors.New("min-age tidak boleh negatif")
	}
	result := &OrphanCleanupResult{DryRun: !apply}
	base := store.SignaturesDir()
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == base {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, relErr := filepath.Rel(store.root, p)
		if relErr != nil {
			return relErr
		}
		key := filepath.ToSlash(rel)
		result.Scanned++
		if _, ok := referenced[key]; ok {
			result.Referenced++
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		if now.Sub(info.ModTime()) <= minAge {
			result.TooYoung++
			return nil
		}
		candidate := OrphanCandidate{Key: key, Size: info.Size(), ModTime: info.ModTime()}
		result.Candidates = append(result.Candidates, candidate)
		result.TotalBytes += candidate.Size
		if apply {
			if delErr := store.Delete(ctx, key); delErr != nil {
				return delErr
			}
			result.Deleted = append(result.Deleted, key)
			result.DeletedBytes += candidate.Size
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("pindai berkas yatim: %w", err)
	}
	sort.Slice(result.Candidates, func(i, j int) bool { return result.Candidates[i].Key < result.Candidates[j].Key })
	sort.Strings(result.Deleted)
	if out != nil {
		mode := "DRY_RUN"
		if apply {
			mode = "APPLY"
		}
		for _, c := range result.Candidates {
			action := "kandidat"
			if apply {
				action = "dihapus"
			}
			_, _ = fmt.Fprintf(out, "[%s] %s %s (%d bytes, mtime=%s)\n",
				mode, action, c.Key, c.Size, c.ModTime.UTC().Format(time.RFC3339))
		}
		_, _ = fmt.Fprintf(out, "mode=%s dipindai=%d direferensikan=%d terlalu_baru=%d yatim=%d total_byte=%d dihapus=%d byte_dihapus=%d\n",
			mode, result.Scanned, result.Referenced, result.TooYoung,
			len(result.Candidates), result.TotalBytes, len(result.Deleted), result.DeletedBytes)
	}
	return result, nil
}
