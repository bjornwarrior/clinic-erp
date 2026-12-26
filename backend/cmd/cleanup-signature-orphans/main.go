package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/username/project-erp/backend/internal/shared/storage"
)

func main() {
	apply := flag.Bool("apply", false, "hapus berkas yatim yang lebih tua dari --min-age")
	dryRun := flag.Bool("dry-run", false, "hanya tampilkan kandidat berkas yatim tanpa menghapus (default)")
	minAge := flag.Duration("min-age", 24*time.Hour, "usia minimum berkas yatim sebelum boleh dihapus saat --apply")
	flag.Parse()

	if *apply && *dryRun {
		fmt.Fprintln(os.Stderr, "flag --apply dan --dry-run tidak boleh digunakan bersamaan")
		os.Exit(2)
	}
	if *minAge < 0 {
		fmt.Fprintln(os.Stderr, "flag --min-age tidak boleh negatif")
		os.Exit(2)
	}

	_ = godotenv.Load()
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL wajib diisi")
		os.Exit(1)
	}
	root := strings.TrimSpace(os.Getenv("STORAGE_LOCAL_ROOT"))
	if root == "" {
		root = "/var/lib/erp/storage"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	store, err := storage.NewLocalStorage(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gagal menyiapkan penyimpanan privat: %v\n", err)
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gagal terhubung ke database: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "database tidak merespons: %v\n", err)
		os.Exit(1)
	}

	rows, err := pool.Query(ctx, `SELECT signature_image_key
		FROM documents.document_signatures
		WHERE signature_image_key IS NOT NULL
		  AND BTRIM(signature_image_key) <> ''`)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gagal membaca referensi gambar tanda tangan: %v\n", err)
		os.Exit(1)
	}
	referenced := make(map[string]struct{})
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			fmt.Fprintf(os.Stderr, "gagal membaca baris referensi gambar: %v\n", err)
			os.Exit(1)
		}
		referenced[strings.TrimSpace(key)] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		fmt.Fprintf(os.Stderr, "gagal membaca daftar referensi gambar: %v\n", err)
		os.Exit(1)
	}
	rows.Close()

	result, err := storage.CleanupOrphans(ctx, store, referenced, *minAge, *apply, time.Now(), os.Stdout)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "pembersihan dibatalkan")
		} else {
			fmt.Fprintf(os.Stderr, "pembersihan berkas yatim gagal: %v\n", err)
		}
		os.Exit(1)
	}
	_ = result
}
