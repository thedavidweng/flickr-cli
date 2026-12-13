package cache

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
)

// DB is the cache database.
type DB struct {
	conn    *sql.DB
	profile string
}

// Open opens or creates the cache database.
func Open(path, profile string) (*DB, error) {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("creating cache dir: %w", err)
		}
	}

	conn, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("opening cache: %w", err)
	}

	if _, err := conn.Exec(Schema); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("creating schema: %w", err)
	}

	return &DB{conn: conn, profile: profile}, nil
}

func (db *DB) Close() error {
	return db.conn.Close()
}

// Stats returns cache statistics.
func (db *DB) Stats() (*CacheStats, error) {
	stats := &CacheStats{}
	err := db.conn.QueryRow(
		`SELECT (SELECT COUNT(*) FROM albums WHERE profile=?),
			(SELECT COUNT(*) FROM photos WHERE profile=?),
			(SELECT COUNT(*) FROM checksums WHERE profile=?),
			(SELECT COUNT(*) FROM jobs WHERE profile=?)`,
		db.profile, db.profile, db.profile, db.profile,
	).Scan(&stats.Counts.Albums, &stats.Counts.Photos, &stats.Counts.Checksums, &stats.Counts.Jobs)
	if err != nil {
		return nil, err
	}
	return stats, nil
}

func (db *DB) UpsertAlbum(id, title, payloadJSON string) error {
	_, err := db.conn.Exec(
		"INSERT OR REPLACE INTO albums (profile, id, title, payload_json, updated_at) VALUES (?, ?, ?, ?, ?)",
		db.profile, id, title, payloadJSON, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (db *DB) UpsertPhoto(id, payloadJSON string) error {
	_, err := db.conn.Exec(
		"INSERT OR REPLACE INTO photos (profile, id, payload_json, updated_at) VALUES (?, ?, ?, ?)",
		db.profile, id, payloadJSON, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

// AlbumUpsert is one row of a batch album upsert.
type AlbumUpsert struct {
	ID          string
	Title       string
	PayloadJSON string
}

// PhotoUpsert is one row of a batch photo upsert.
type PhotoUpsert struct {
	ID          string
	PayloadJSON string
}

// UpsertAlbums inserts or updates albums in a single transaction.
func (db *DB) UpsertAlbums(ctx context.Context, items []AlbumUpsert) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx,
		"INSERT OR REPLACE INTO albums (profile, id, title, payload_json, updated_at) VALUES (?, ?, ?, ?, ?)")
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer func() { _ = stmt.Close() }()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, item := range items {
		if _, err := stmt.ExecContext(ctx, db.profile, item.ID, item.Title, item.PayloadJSON, now); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// UpsertPhotos inserts or updates photos in a single transaction.
func (db *DB) UpsertPhotos(ctx context.Context, items []PhotoUpsert) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx,
		"INSERT OR REPLACE INTO photos (profile, id, payload_json, updated_at) VALUES (?, ?, ?, ?)")
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer func() { _ = stmt.Close() }()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, item := range items {
		if _, err := stmt.ExecContext(ctx, db.profile, item.ID, item.PayloadJSON, now); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) UpsertChecksum(photoID, algorithm, value string) error {
	_, err := db.conn.Exec(
		"INSERT OR REPLACE INTO checksums (profile, photo_id, algorithm, value, updated_at) VALUES (?, ?, ?, ?, ?)",
		db.profile, photoID, algorithm, value, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

// CacheStats contains cache statistics.
type CacheStats struct {
	Path   string `json:"path"`
	Counts struct {
		Albums    int `json:"albums"`
		Photos    int `json:"photos"`
		Checksums int `json:"checksums"`
		Jobs      int `json:"jobs"`
	} `json:"counts"`
}

// Cleanup removes old entries from the cache.
func (db *DB) Cleanup(olderThan time.Duration) (int, error) {
	cutoff := time.Now().UTC().Add(-olderThan).Format(time.RFC3339)

	result, err := db.conn.Exec("DELETE FROM jobs WHERE updated_at < ?", cutoff)
	if err != nil {
		return 0, err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("getting rows affected: %w", err)
	}
	return int(rows), nil
}

// StatFile returns the size of the cache file at the given path.
func StatFile(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
