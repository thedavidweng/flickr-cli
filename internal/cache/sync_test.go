package cache

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
)

func TestSyncAlbums(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"album-1","title":{"_content":"Test Album"},"photos":10}]}}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	result, err := Sync(context.Background(), db, client, SyncOptions{Albums: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.AlbumsSynced != 1 {
		t.Errorf("expected 1 album synced, got %d", result.AlbumsSynced)
	}
}

func TestSyncPhotos(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"photo-1","title":"Test Photo"}],"page":1,"pages":1,"per_page":500,"total":1}}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	result, err := Sync(context.Background(), db, client, SyncOptions{Photos: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.PhotosSynced != 1 {
		t.Errorf("expected 1 photo synced, got %d", result.PhotosSynced)
	}
}

func TestSyncPhotosPagination(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		if callCount == 1 {
			// Page 1 of 2: return 2 photos
			_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"photo-1","title":"Photo 1"},{"id":"photo-2","title":"Photo 2"}],"page":1,"pages":2,"per_page":2,"total":3}}`))
		} else {
			// Page 2 of 2: return 1 photo
			_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"photo-3","title":"Photo 3"}],"page":2,"pages":2,"per_page":2,"total":3}}`))
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	result, err := Sync(context.Background(), db, client, SyncOptions{Photos: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.PhotosSynced != 3 {
		t.Errorf("expected 3 photos synced across 2 pages, got %d", result.PhotosSynced)
	}
	if callCount != 2 {
		t.Errorf("expected 2 API calls (one per page), got %d", callCount)
	}
}

func TestBatchUpsertPhotos(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	items := []PhotoUpsert{
		{ID: "p1", PayloadJSON: `{"id":"p1"}`},
		{ID: "p2", PayloadJSON: `{"id":"p2"}`},
		{ID: "p3", PayloadJSON: `{"id":"p3"}`},
	}
	if err := db.UpsertPhotos(context.Background(), items); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stats, err := db.Stats()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.Counts.Photos != 3 {
		t.Errorf("expected 3 photos, got %d", stats.Counts.Photos)
	}

	items[0].PayloadJSON = `{"id":"p1","updated":true}`
	if err := db.UpsertPhotos(context.Background(), items[:1]); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	stats, _ = db.Stats()
	if stats.Counts.Photos != 3 {
		t.Errorf("expected upsert not insert, got %d photos", stats.Counts.Photos)
	}
}

func TestBatchUpsertAlbums(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	items := []AlbumUpsert{
		{ID: "a1", Title: "One", PayloadJSON: `{"id":"a1"}`},
		{ID: "a2", Title: "Two", PayloadJSON: `{"id":"a2"}`},
	}
	if err := db.UpsertAlbums(context.Background(), items); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stats, _ := db.Stats()
	if stats.Counts.Albums != 2 {
		t.Errorf("expected 2 albums, got %d", stats.Counts.Albums)
	}
}

func TestBatchUpsertEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	if err := db.UpsertPhotos(context.Background(), nil); err != nil {
		t.Errorf("empty batch should be a no-op, got %v", err)
	}
	if err := db.UpsertAlbums(context.Background(), nil); err != nil {
		t.Errorf("empty batch should be a no-op, got %v", err)
	}
}

func TestBatchUpsertRollbackOnCanceledContext(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	items := []PhotoUpsert{{ID: "p1", PayloadJSON: `{"id":"p1"}`}}
	if err := db.UpsertPhotos(ctx, items); err == nil {
		t.Fatal("expected error with canceled context")
	}

	stats, _ := db.Stats()
	if stats.Counts.Photos != 0 {
		t.Errorf("expected no partial writes after rollback, got %d photos", stats.Counts.Photos)
	}

	albumItems := []AlbumUpsert{{ID: "a1", Title: "One", PayloadJSON: `{"id":"a1"}`}}
	if err := db.UpsertAlbums(ctx, albumItems); err == nil {
		t.Fatal("expected error with canceled context")
	}

	stats, _ = db.Stats()
	if stats.Counts.Albums != 0 {
		t.Errorf("expected no partial writes after rollback, got %d albums", stats.Counts.Albums)
	}
}

func TestSyncAlbumsPagination(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		if callCount == 1 {
			_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"album-1","title":{"_content":"A1"},"photos":1}],"page":1,"pages":2,"perpage":1,"total":2}}`))
		} else {
			_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"album-2","title":{"_content":"A2"},"photos":1}],"page":2,"pages":2,"perpage":1,"total":2}}`))
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "test.sqlite")

	db, _ := Open(path, "default")
	defer func() { _ = db.Close() }()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	result, err := Sync(context.Background(), db, client, SyncOptions{Albums: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.AlbumsSynced != 2 {
		t.Errorf("expected 2 albums synced across 2 pages, got %d", result.AlbumsSynced)
	}
	if callCount != 2 {
		t.Errorf("expected 2 API calls, got %d", callCount)
	}
}
