package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

func writeTestCLIConfig(tb testing.TB, serverURL string, auditLog bool) string {
	tb.Helper()
	cfgDir := tb.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	auditLine := ""
	if auditLog {
		auditLine = fmt.Sprintf("    audit_log_path: %s\n", filepath.Join(cfgDir, "audit.jsonl"))
	}
	cfgContent := fmt.Sprintf(`schema_version: "2026-06-02"
default_profile: default
profiles:
  default:
    api_key: test-api-key
    api_secret: test-api-secret
    oauth_token: test-token
    oauth_token_secret: test-secret
%s    endpoints:
      rest: %s/services/rest/
`, auditLine, serverURL)
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0o600); err != nil {
		tb.Fatal(err)
	}
	return cfgPath
}

func TestGetClientNoConfig(t *testing.T) {
	app := &AppContext{
		ConfigFile: "/nonexistent/config.yaml",
		Profile:    "default",
	}

	_, _, err := getClient(app)
	if err == nil {
		t.Error("expected error for nonexistent config")
	}
}

func TestRequireAuthNotAuthenticated(t *testing.T) {
	buf := new(bytes.Buffer)
	r := &output.Renderer{Out: buf, Err: buf, JSON: true}
	meta := output.RuntimeMetaInput{
		Command:   "test",
		Profile:   "default",
		RequestID: "req-1",
		StartedAt: time.Now(),
	}

	client := &flickr.Client{}
	err := requireAuth(r, meta, client)

	if err == nil {
		t.Fatal("expected error from requireAuth")
	}

	if buf.Len() == 0 {
		t.Fatal("expected error output")
	}

	var env model.Envelope
	if jsonErr := json.Unmarshal(buf.Bytes(), &env); jsonErr != nil {
		t.Fatalf("failed to unmarshal envelope: %v", jsonErr)
	}
	if env.OK {
		t.Error("expected ok=false")
	}
	if env.Error == nil {
		t.Fatal("expected error body")
	}
	if env.Error.Code != model.ErrAuthRequired {
		t.Errorf("expected AUTH_REQUIRED, got %s", env.Error.Code)
	}
}

func TestAlbumPhotoBatchParallelPreservesOrder(t *testing.T) {
	photoIDs := []string{"photo-3", "photo-1", "photo-2", "photo-5", "photo-4", "photo-6"}
	var active atomic.Int32
	var maxActive atomic.Int32
	var calls atomic.Int32
	var reorderedIDs atomic.Value
	var orderMu sync.Mutex
	albumOrder := make([]string, 0, len(photoIDs))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.FormValue("method") {
		case "flickr.photosets.addPhoto":
			calls.Add(1)
			current := active.Add(1)
			for {
				observed := maxActive.Load()
				if current <= observed || maxActive.CompareAndSwap(observed, current) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
			orderMu.Lock()
			albumOrder = append(albumOrder, r.FormValue("photo_id"))
			orderMu.Unlock()
			active.Add(-1)
			_, _ = fmt.Fprint(w, `{"stat":"ok"}`)
		case "flickr.photosets.getPhotos":
			orderMu.Lock()
			photos := append([]string(nil), albumOrder...)
			orderMu.Unlock()
			var b strings.Builder
			b.WriteString("{\"stat\":\"ok\",\"photoset\":{\"id\":\"album-1\",\"photo\":[")
			for i, id := range photos {
				if i > 0 {
					b.WriteByte(',')
				}
				fmt.Fprintf(&b, "{\"id\":%q}", id)
			}
			b.WriteString("],\"page\":1,\"pages\":1,\"perpage\":500}}")
			_, _ = fmt.Fprint(w, b.String())
		case "flickr.photosets.reorderPhotos":
			ids := r.FormValue("photo_ids")
			reorderedIDs.Store(ids)
			orderMu.Lock()
			albumOrder = append([]string(nil), strings.Split(ids, ",")...)
			orderMu.Unlock()
			_, _ = fmt.Fprint(w, `{"stat":"ok"}`)
		default:
			http.Error(w, "unexpected method", http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	buf := new(bytes.Buffer)
	cmd := &cobra.Command{}
	cmd.SetOut(buf)
	cmd.SetErr(io.Discard)
	cmd.Flags().StringSlice("photo-id", nil, "")
	for _, id := range photoIDs {
		if err := cmd.Flags().Set("photo-id", id); err != nil {
			t.Fatal(err)
		}
	}
	app := &AppContext{
		ConfigFile:  writeTestCLIConfig(t, server.URL, true),
		Profile:     "default",
		JSON:        true,
		Concurrency: 3,
		RequestID:   "batch-test",
		StartedAt:   time.Now(),
	}
	cmd.SetContext(WithAppContext(context.Background(), app))

	if err := albumsAddPhotosCmd.RunE(cmd, []string{"album-1"}); err != nil {
		t.Fatalf("RunE returned error: %v", err)
	}
	if got := calls.Load(); got != int32(len(photoIDs)) {
		t.Errorf("expected %d API calls, got %d", len(photoIDs), got)
	}
	if got := maxActive.Load(); got < 2 {
		t.Errorf("expected parallel API calls, max active was %d", got)
	}
	if got := maxActive.Load(); got > 3 {
		t.Errorf("expected at most 3 active API calls, got %d", got)
	}

	env := parseEnvelope(t, buf)
	data, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("expected data map, got %T", env.Data)
	}
	added, ok := data["added"].([]any)
	if !ok {
		t.Fatalf("expected added array, got %T", data["added"])
	}
	if len(added) != len(photoIDs) {
		t.Fatalf("expected %d added photos, got %d", len(photoIDs), len(added))
	}
	for i, id := range photoIDs {
		if added[i] != id {
			t.Errorf("added[%d] = %v, expected %s", i, added[i], id)
		}
	}
	gotReorderedIDs, ok := reorderedIDs.Load().(string)
	if !ok {
		t.Fatal("expected album photo reorder call")
	}
	if want := strings.Join(photoIDs, ","); gotReorderedIDs != want {
		t.Errorf("reordered photo IDs = %q, expected %q", gotReorderedIDs, want)
	}
	orderMu.Lock()
	finalOrder := append([]string(nil), albumOrder...)
	orderMu.Unlock()
	if len(finalOrder) != len(photoIDs) {
		t.Fatalf("expected %d album photos, got %d", len(photoIDs), len(finalOrder))
	}
	for i, id := range photoIDs {
		if finalOrder[i] != id {
			t.Errorf("album order[%d] = %s, expected %s", i, finalOrder[i], id)
		}
	}
}

func TestGalleriesPhotosPreservesNullPhotoList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("method") != "flickr.galleries.getPhotos" {
			http.Error(w, "unexpected method", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"stat":"ok","gallery":{"id":"gallery-1","title":"Test Gallery"},"photos":{"photo":null,"page":1,"pages":1,"perpage":100,"total":0}}`)
	}))
	defer server.Close()

	buf := new(bytes.Buffer)
	cmd := &cobra.Command{}
	cmd.SetOut(buf)
	cmd.SetErr(io.Discard)
	app := &AppContext{
		ConfigFile: writeTestCLIConfig(t, server.URL, false),
		Profile:    "default",
		JSON:       true,
		RequestID:  "gallery-null-test",
		StartedAt:  time.Now(),
	}
	cmd.SetContext(WithAppContext(context.Background(), app))

	if err := galleriesPhotosCmd.RunE(cmd, []string{"gallery-1"}); err != nil {
		t.Fatalf("RunE returned error: %v", err)
	}

	var envelope map[string]any
	if err := json.Unmarshal(buf.Bytes(), &envelope); err != nil {
		t.Fatalf("failed to unmarshal envelope: %v", err)
	}
	data, ok := envelope["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data map, got %T", envelope["data"])
	}
	photos, present := data["photos"]
	if !present {
		t.Fatal("expected photos key")
	}
	if photos != nil {
		t.Fatalf("expected photos to be null, got %#v", photos)
	}
}

func TestPhotosShowThrottledMissingPhotoSkipsOptionalCalls(t *testing.T) {
	var infoCalls, sizeCalls, contextCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.FormValue("method") {
		case "flickr.photos.getInfo":
			infoCalls.Add(1)
			_, _ = fmt.Fprint(w, `{"stat":"fail","code":112,"message":"photo not found"}`)
		case "flickr.photos.getSizes":
			sizeCalls.Add(1)
			_, _ = fmt.Fprint(w, `{"stat":"ok","sizes":{"size":[]}}`)
		case "flickr.photos.getAllContexts":
			contextCalls.Add(1)
			_, _ = fmt.Fprint(w, `{"stat":"ok","set":[],"pool":[]}`)
		default:
			http.Error(w, "unexpected method", http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	buf := new(bytes.Buffer)
	cmd := &cobra.Command{}
	cmd.SetOut(buf)
	cmd.SetErr(io.Discard)
	app := &AppContext{
		ConfigFile:      writeTestCLIConfig(t, server.URL, false),
		Profile:         "default",
		JSON:            true,
		RequestInterval: 500 * time.Millisecond,
		RequestID:       "photos-show-missing-test",
		StartedAt:       time.Now(),
	}
	cmd.SetContext(WithAppContext(context.Background(), app))

	started := time.Now()
	if err := photosShowCmd.RunE(cmd, []string{"missing-photo"}); err == nil {
		t.Fatal("expected missing-photo error")
	}
	if elapsed := time.Since(started); elapsed >= 900*time.Millisecond {
		t.Fatalf("expected lookup to return before throttled optional calls, took %s", elapsed)
	}
	if got := infoCalls.Load(); got != 1 {
		t.Errorf("expected 1 getInfo call, got %d", got)
	}
	if got := sizeCalls.Load(); got != 0 {
		t.Errorf("expected no getSizes calls, got %d", got)
	}
	if got := contextCalls.Load(); got != 0 {
		t.Errorf("expected no getAllContexts calls, got %d", got)
	}
}

func BenchmarkPhotosShow(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.FormValue("method")
		if method == "" {
			method = r.URL.Query().Get("method")
		}
		time.Sleep(5 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		switch method {
		case "flickr.photos.getInfo":
			_, _ = fmt.Fprint(w, `{"stat":"ok","photo":{"id":"photo-1","title":{"_content":"Benchmark photo"},"description":{"_content":""},"owner":{"nsid":"benchmark-user"},"tags":{"tag":[]}}}`)
		case "flickr.photos.getSizes":
			_, _ = fmt.Fprint(w, `{"stat":"ok","sizes":{"size":[{"label":"Large","width":1024,"height":768,"source":"https://example.com/photo.jpg","url":"https://example.com/photo.jpg"}]}}`)
		case "flickr.photos.getAllContexts":
			_, _ = fmt.Fprint(w, `{"stat":"ok","set":[],"pool":[]}`)
		default:
			_, _ = fmt.Fprint(w, `{"stat":"ok"}`)
		}
	}))
	defer server.Close()

	cfgPath := writeTestCLIConfig(b, server.URL, false)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cmd := &cobra.Command{}
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		app := &AppContext{
			ConfigFile:  cfgPath,
			Profile:     "default",
			Concurrency: 4,
			RequestID:   "benchmark-request",
			StartedAt:   time.Now(),
		}
		cmd.SetContext(WithAppContext(context.Background(), app))
		if err := photosShowCmd.RunE(cmd, []string{"photo-1"}); err != nil {
			b.Fatal(err)
		}
	}
}
