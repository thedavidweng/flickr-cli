package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
)

func TestBuildPlanAlbums(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.FormValue("method") {
		case "flickr.photosets.getList":
			_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"album-1","title":{"_content":"Vacation"},"photos":2}]}}`))
		case "flickr.photosets.getPhotos":
			_, _ = w.Write([]byte(`{"stat":"ok","photoset":{"id":"album-1","photo":[{"id":"photo-1","title":"Sunset"},{"id":"photo-2","title":"Beach"}],"page":1,"pages":1,"perpage":100,"total":2}}`))
		default:
			_, _ = w.Write([]byte(`{"stat":"ok"}`))
		}
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	opts := BackupPlanOptions{
		Mode:        BackupAlbums,
		AlbumTitles: []string{"Vacation"},
		Size:        "original",
	}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(plan.Items))
	}
	// Verify actual photo IDs, not the album ID.
	ids := map[string]bool{}
	for _, item := range plan.Items {
		if item.PhotoID == "album-1" {
			t.Errorf("PhotoID must be the photo ID, not the album ID; got %q", item.PhotoID)
		}
		if item.AlbumID != "album-1" {
			t.Errorf("expected AlbumID album-1, got %q", item.AlbumID)
		}
		ids[item.PhotoID] = true
	}
	if !ids["photo-1"] || !ids["photo-2"] {
		t.Errorf("expected photo-1 and photo-2 in plan, got %v", ids)
	}
}

func TestBuildPlanAlbumsAll(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.FormValue("method") {
		case "flickr.photosets.getList":
			_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"album-1","title":{"_content":"Vacation"},"photos":2}]}}`))
		case "flickr.photosets.getPhotos":
			_, _ = w.Write([]byte(`{"stat":"ok","photoset":{"id":"album-1","photo":[{"id":"photo-1","title":"Sunset"},{"id":"photo-2","title":"Beach"}],"page":1,"pages":1,"perpage":100,"total":2}}`))
		default:
			_, _ = w.Write([]byte(`{"stat":"ok"}`))
		}
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	opts := BackupPlanOptions{
		Mode: BackupAlbums,
		All:  true,
		Size: "original",
	}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(plan.Items))
	}
	for _, item := range plan.Items {
		if item.PhotoID == "album-1" {
			t.Errorf("PhotoID must be the photo ID, not the album ID; got %q", item.PhotoID)
		}
		if item.AlbumID != "album-1" {
			t.Errorf("expected AlbumID album-1, got %q", item.AlbumID)
		}
	}
}

func TestBuildPlanAlbumsNoSelection(t *testing.T) {
	client := &flickr.Client{
		APIKey: "test-key",
		HTTP:   http.DefaultClient,
	}

	opts := BackupPlanOptions{
		Mode: BackupAlbums,
		Size: "original",
	}

	_, err := BuildPlan(context.Background(), client, &opts)
	if err == nil {
		t.Error("expected error for no album selection")
	}
}

func TestBuildPlanUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"photo-1","title":"Test"}]}}`))
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	opts := BackupPlanOptions{
		Mode:   BackupUser,
		UserID: "me",
		Size:   "original",
	}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Items) != 1 {
		t.Errorf("expected 1 item, got %d", len(plan.Items))
	}
}

func TestBuildPlanIDDirs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"photo-1","title":"Test"}]}}`))
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	opts := BackupPlanOptions{
		Mode: BackupIDDirs,
		Size: "original",
	}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Items) != 1 {
		t.Errorf("expected 1 item, got %d", len(plan.Items))
	}
}

func TestBuildPlanAlbumsPagination(t *testing.T) {
	getListCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.FormValue("method") {
		case "flickr.photosets.getList":
			getListCalls++
			if getListCalls == 1 {
				// Page 1 of 2: 2 albums
				_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"a1","title":{"_content":"Album 1"},"photos":5},{"id":"a2","title":{"_content":"Album 2"},"photos":3}],"page":1,"pages":2,"perpage":2,"total":3}}`))
			} else {
				// Page 2 of 2: 1 album
				_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[{"id":"a3","title":{"_content":"Album 3"},"photos":7}],"page":2,"pages":2,"perpage":2,"total":3}}`))
			}
		case "flickr.photosets.getPhotos":
			albumID := r.FormValue("photoset_id")
			switch albumID {
			case "a1":
				_, _ = w.Write([]byte(`{"stat":"ok","photoset":{"id":"a1","photo":[{"id":"p1","title":"P1"},{"id":"p2","title":"P2"}],"page":1,"pages":1,"perpage":100,"total":2}}`))
			case "a2":
				_, _ = w.Write([]byte(`{"stat":"ok","photoset":{"id":"a2","photo":[{"id":"p3","title":"P3"}],"page":1,"pages":1,"perpage":100,"total":1}}`))
			case "a3":
				_, _ = w.Write([]byte(`{"stat":"ok","photoset":{"id":"a3","photo":[{"id":"p4","title":"P4"},{"id":"p5","title":"P5"}],"page":1,"pages":1,"perpage":100,"total":2}}`))
			default:
				_, _ = w.Write([]byte(`{"stat":"ok","photoset":{"photo":[],"page":1,"pages":1,"perpage":100,"total":0}}`))
			}
		default:
			_, _ = w.Write([]byte(`{"stat":"ok"}`))
		}
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	opts := BackupPlanOptions{
		Mode: BackupAlbums,
		All:  true,
		Size: "original",
	}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 3 albums with 2+1+2=5 total photos
	if len(plan.Items) != 5 {
		t.Errorf("expected 5 items across 3 albums, got %d", len(plan.Items))
	}
	// Verify no item has an album ID as its photo ID.
	for _, item := range plan.Items {
		if item.PhotoID == "a1" || item.PhotoID == "a2" || item.PhotoID == "a3" {
			t.Errorf("PhotoID should be a photo ID, not album ID %q", item.PhotoID)
		}
	}
	if getListCalls != 2 {
		t.Errorf("expected 2 getList calls (one per page), got %d", getListCalls)
	}
}

func TestBuildPlanAlbumsParallelPreservesOrder(t *testing.T) {
	var active atomic.Int32
	var maxActive atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.FormValue("method") {
		case "flickr.photosets.getList":
			_, _ = w.Write([]byte(`{"stat":"ok","photosets":{"photoset":[
				{"id":"a1","title":{"_content":"Album 1"},"photos":1},
				{"id":"a2","title":{"_content":"Album 2"},"photos":1},
				{"id":"a3","title":{"_content":"Album 3"},"photos":1},
				{"id":"a4","title":{"_content":"Album 4"},"photos":1},
				{"id":"a5","title":{"_content":"Album 5"},"photos":1},
				{"id":"a6","title":{"_content":"Album 6"},"photos":1},
				{"id":"a7","title":{"_content":"Album 7"},"photos":1},
				{"id":"a8","title":{"_content":"Album 8"},"photos":1}
			],"page":1,"pages":1,"perpage":500,"total":8}}`))
		case "flickr.photosets.getPhotos":
			current := active.Add(1)
			for {
				old := maxActive.Load()
				if current <= old || maxActive.CompareAndSwap(old, current) {
					break
				}
			}
			albumID := r.FormValue("photoset_id")
			if albumID == "a1" {
				time.Sleep(50 * time.Millisecond)
			} else {
				time.Sleep(25 * time.Millisecond)
			}
			active.Add(-1)
			_, _ = fmt.Fprintf(w, `{"stat":"ok","photoset":{"id":%q,"photo":[{"id":%q,"title":"Photo"}],"page":1,"pages":1,"perpage":500,"total":1}}`, albumID, albumID+"-photo")
		default:
			_, _ = w.Write([]byte(`{"stat":"ok"}`))
		}
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}
	opts := BackupPlanOptions{Mode: BackupAlbums, All: true, Size: "original"}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Items) != 8 {
		t.Fatalf("expected 8 items, got %d", len(plan.Items))
	}
	for i, item := range plan.Items {
		want := fmt.Sprintf("a%d-photo", i+1)
		if item.PhotoID != want {
			t.Errorf("item %d PhotoID = %q, want %q", i, item.PhotoID, want)
		}
	}
	if peak := maxActive.Load(); peak < 2 {
		t.Errorf("expected parallel album photo requests, peak %d", peak)
	} else if peak > 8 {
		t.Errorf("expected at most 8 album photo workers, peak %d", peak)
	}
}

func TestBuildPlanUserPagination(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		if callCount == 1 {
			_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"p1","title":"Photo 1"},{"id":"p2","title":"Photo 2"}],"page":1,"pages":2,"perpage":2,"total":3}}`))
		} else {
			_, _ = w.Write([]byte(`{"stat":"ok","photos":{"photo":[{"id":"p3","title":"Photo 3"}],"page":2,"pages":2,"perpage":2,"total":3}}`))
		}
	}))
	defer server.Close()

	client := &flickr.Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: flickr.Endpoints{REST: server.URL + "/"},
	}

	opts := BackupPlanOptions{
		Mode:   BackupUser,
		UserID: "me",
		Size:   "original",
	}

	plan, err := BuildPlan(context.Background(), client, &opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Items) != 3 {
		t.Errorf("expected 3 items across 2 pages, got %d", len(plan.Items))
	}
	if callCount != 2 {
		t.Errorf("expected 2 API calls (one per page), got %d", callCount)
	}
}

func BenchmarkBuildAlbumPlan(b *testing.B) {
	var albumList strings.Builder
	albumList.WriteString(`{"photosets":{"photoset":[`)
	for i := range 16 {
		if i > 0 {
			albumList.WriteByte(',')
		}
		fmt.Fprintf(&albumList, `{"id":"album-%02d","title":{"_content":"Album %02d"},"photos":1}`, i, i)
	}
	albumList.WriteString(`],"page":1,"pages":1,"perpage":500,"total":16}}`)
	albumListJSON := albumList.String()

	mock := &mockFlickrAPI{callHandler: func(method string, params map[string]string) (json.RawMessage, error) {
		switch method {
		case "flickr.photosets.getList":
			return json.RawMessage(albumListJSON), nil
		case "flickr.photosets.getPhotos":
			time.Sleep(2 * time.Millisecond)
			albumID := params["photoset_id"]
			return json.RawMessage(fmt.Sprintf(`{"photoset":{"id":%q,"photo":[{"id":%q,"title":"Photo"}],"page":1,"pages":1,"perpage":500,"total":1}}`, albumID, albumID+"-photo")), nil
		default:
			return nil, nil
		}
	}}
	opts := BackupPlanOptions{Mode: BackupAlbums, All: true, Size: "original"}

	b.ResetTimer()
	for b.Loop() {
		if _, err := BuildPlan(context.Background(), mock, &opts); err != nil {
			b.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestBuildPlanInvalidMode(t *testing.T) {
	client := &flickr.Client{
		APIKey: "test-key",
		HTTP:   http.DefaultClient,
	}

	opts := BackupPlanOptions{
		Mode: "invalid",
		Size: "original",
	}

	_, err := BuildPlan(context.Background(), client, &opts)
	if err == nil {
		t.Error("expected error for invalid mode")
	}
}
