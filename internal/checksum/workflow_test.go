package checksum

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/testutil"
)

// --- downloadAndHash ---

func TestDownloadAndHash(t *testing.T) {
	fixture := []byte("hello world")
	expectedHash := fmt.Sprintf("%x", md5.Sum(fixture))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	hash, err := downloadAndHash(context.Background(), server.Client(), server.URL+"/photo.jpg", "md5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hash != expectedHash {
		t.Errorf("expected hash %s, got %s", expectedHash, hash)
	}
}

func TestDownloadAndHashHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer server.Close()

	_, err := downloadAndHash(context.Background(), server.Client(), server.URL+"/photo.jpg", "md5")
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

func TestDownloadAndHashSHA1(t *testing.T) {
	fixture := []byte("test sha1 content")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	hash, err := downloadAndHash(context.Background(), server.Client(), server.URL+"/photo.jpg", "sha1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(hash) != 40 {
		t.Errorf("expected 40 char SHA1 hash, got %d chars: %s", len(hash), hash)
	}
}

// --- photoHasChecksum ---

func TestPhotoHasChecksumFound(t *testing.T) {
	fake := testutil.NewFakeFlickr(t)
	fake.Photos["p1"] = testutil.FakePhoto{
		ID:    "p1",
		Title: "Test",
		Owner: "test-user-123",
		Tags:  "checksum:md5=abc123,nature",
	}

	has, err := photoHasChecksum(context.Background(), fake.Client(), "p1", "md5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !has {
		t.Error("expected photo to have md5 checksum")
	}
}

func TestPhotoHasChecksumNotFound(t *testing.T) {
	fake := testutil.NewFakeFlickr(t)
	fake.Photos["p2"] = testutil.FakePhoto{
		ID:    "p2",
		Title: "No checksum",
		Owner: "test-user-123",
		Tags:  "nature,landscape",
	}

	has, err := photoHasChecksum(context.Background(), fake.Client(), "p2", "md5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if has {
		t.Error("expected photo to NOT have md5 checksum")
	}
}

// --- originalSourceURL ---

func TestOriginalSourceURLFound(t *testing.T) {
	fake := testutil.NewFakeFlickr(t)
	fake.Photos["p1"] = testutil.FakePhoto{
		ID:    "p1",
		Title: "Test",
		Owner: "test-user-123",
	}

	url, err := originalSourceURL(context.Background(), fake.Client(), "p1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if url == "" {
		t.Error("expected non-empty source URL")
	}
}

// --- verifyPhoto ---

func TestVerifyPhotoMatching(t *testing.T) {
	fixture := []byte("photo bytes for checksum test")
	expectedHash := fmt.Sprintf("%x", md5.Sum(fixture))

	photoServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer photoServer.Close()

	fake := testutil.NewFakeFlickr(t)
	machineTag := FormatMachineTag("md5", expectedHash)
	fake.Photos["p1"] = testutil.FakePhoto{
		ID:    "p1",
		Title: "Test Photo",
		Owner: "test-user-123",
		Tags:  machineTag,
	}
	fake.PhotoSizes["p1"] = []testutil.FakeSize{
		{Label: "Original", Source: photoServer.URL + "/p1.jpg", Width: 4000, Height: 3000},
	}

	result := verifyPhoto(context.Background(), fake.Client(), photoServer.Client(), "p1")
	if result.Status != VerifyValid {
		t.Errorf("expected VerifyValid, got %v (error: %s)", result.Status, result.Error)
	}
	if result.Expected != expectedHash {
		t.Errorf("expected hash %s, got %s", expectedHash, result.Expected)
	}
}

func TestVerifyPhotoMismatch(t *testing.T) {
	fixture := []byte("actual photo bytes")
	actualHash := fmt.Sprintf("%x", md5.Sum(fixture))
	wrongHash := "0000000000000000000000000000dead"

	photoServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer photoServer.Close()

	fake := testutil.NewFakeFlickr(t)
	machineTag := FormatMachineTag("md5", wrongHash)
	fake.Photos["p1"] = testutil.FakePhoto{
		ID:    "p1",
		Title: "Mismatch Photo",
		Owner: "test-user-123",
		Tags:  machineTag,
	}
	fake.PhotoSizes["p1"] = []testutil.FakeSize{
		{Label: "Original", Source: photoServer.URL + "/p1.jpg", Width: 4000, Height: 3000},
	}

	result := verifyPhoto(context.Background(), fake.Client(), photoServer.Client(), "p1")
	if result.Status != VerifyMismatch {
		t.Errorf("expected VerifyMismatch, got %v", result.Status)
	}
	if result.Expected != wrongHash {
		t.Errorf("expected %s, got %s", wrongHash, result.Expected)
	}
	if result.Actual != actualHash {
		t.Errorf("expected actual %s, got %s", actualHash, result.Actual)
	}
}

func TestVerifyPhotoMissingChecksum(t *testing.T) {
	fake := testutil.NewFakeFlickr(t)
	fake.Photos["p1"] = testutil.FakePhoto{
		ID:    "p1",
		Title: "No Checksum",
		Owner: "test-user-123",
		Tags:  "nature",
	}

	result := verifyPhoto(context.Background(), fake.Client(), http.DefaultClient, "p1")
	if result.Status != VerifyMissing {
		t.Errorf("expected VerifyMissing, got %v", result.Status)
	}
}

func BenchmarkDownloadAndHash(b *testing.B) {
	fixture := bytes.Repeat([]byte("benchmark-data"), 8192)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	ctx := context.Background()
	client := server.Client()
	url := server.URL + "/photo.jpg"
	b.ResetTimer()
	for b.Loop() {
		if _, err := downloadAndHash(ctx, client, url, "md5"); err != nil {
			b.Fatal(err)
		}
	}
}

type benchmarkPhoto struct {
	id        string
	tags      string
	sourceURL string
}

type benchmarkFlickrAPI struct {
	flickr.FlickrAPI
	photos []benchmarkPhoto
	byID   map[string]benchmarkPhoto
}

func newBenchmarkFlickrAPI(count int, machineTag, sourceURL string) *benchmarkFlickrAPI {
	api := &benchmarkFlickrAPI{
		photos: make([]benchmarkPhoto, 0, count),
		byID:   make(map[string]benchmarkPhoto, count),
	}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("bench-photo-%02d", i)
		photo := benchmarkPhoto{
			id:        id,
			tags:      machineTag,
			sourceURL: sourceURL + "/" + id + ".jpg",
		}
		api.photos = append(api.photos, photo)
		api.byID[id] = photo
	}
	return api
}

func (a *benchmarkFlickrAPI) Call(_ context.Context, method string, params map[string]string, out any) error {
	switch method {
	case "flickr.people.getPhotos", "flickr.photos.search":
		photos := make([]map[string]string, 0, len(a.photos))
		for _, photo := range a.photos {
			photos = append(photos, map[string]string{"id": photo.id, "title": photo.id})
		}
		return writeBenchmarkJSON(out, map[string]any{
			"photos": map[string]any{
				"photo": photos,
				"total": len(photos),
			},
		})
	case "flickr.photos.getInfo":
		photo := a.byID[params["photo_id"]]
		tags := []map[string]any{}
		if photo.tags != "" {
			tags = append(tags, map[string]any{"raw": photo.tags, "machine": 1})
		}
		return writeBenchmarkJSON(out, map[string]any{
			"photo": map[string]any{
				"id":   photo.id,
				"tags": map[string]any{"tag": tags},
			},
		})
	case "flickr.photos.addTags":
		return nil
	default:
		return nil
	}
}

func (a *benchmarkFlickrAPI) GetSizes(_ context.Context, photoID string) ([]flickr.Size, error) {
	photo := a.byID[photoID]
	return []flickr.Size{{Label: "Original", Source: photo.sourceURL, URL: photo.sourceURL, Media: "photo"}}, nil
}

func writeBenchmarkJSON(out, value any) error {
	if out == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func benchmarkPhotoServer(b *testing.B, fixture []byte) *httptest.Server {
	b.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Millisecond)
		_, _ = w.Write(fixture)
	}))
	b.Cleanup(server.Close)
	return server
}

func BenchmarkTaggerAdd(b *testing.B) {
	fixture := []byte("tagger benchmark photo")
	server := benchmarkPhotoServer(b, fixture)
	api := newBenchmarkFlickrAPI(16, "", server.URL)
	tagger := &Tagger{API: api, HTTP: server.Client()}
	opts := &AddOptions{HashAlgo: "md5", UserID: "me", Page: 1, PerPage: 16}
	ctx := context.Background()

	b.ResetTimer()
	for b.Loop() {
		result, err := tagger.Add(ctx, opts)
		if err != nil {
			b.Fatal(err)
		}
		if result.Added != 16 {
			b.Fatalf("Added = %d, want 16", result.Added)
		}
	}
}

func BenchmarkVerifierVerify(b *testing.B) {
	fixture := []byte("verifier benchmark photo")
	server := benchmarkPhotoServer(b, fixture)
	machineTag := FormatMachineTag("md5", md5Hex(fixture))
	api := newBenchmarkFlickrAPI(16, machineTag, server.URL)
	verifier := &Verifier{API: api, HTTP: server.Client()}
	opts := VerifyOptions{Page: 1, PerPage: 16}
	ctx := context.Background()

	b.ResetTimer()
	for b.Loop() {
		report, err := verifier.Verify(ctx, opts)
		if err != nil {
			b.Fatal(err)
		}
		if report.Summary.Valid != 16 {
			b.Fatalf("Valid = %d, want 16", report.Summary.Valid)
		}
	}
}
