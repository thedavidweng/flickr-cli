package upload

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBuildPlanChecksum(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.jpg")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	files := []LocalFile{
		{Path: path, Name: "test.jpg", Ext: "jpg", Size: 5},
	}

	plan, err := BuildPlan(files, &PlanOptions{
		Dedupe: "checksum",
		Hash:   "md5",
		Tags:   []string{"vacation"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(plan.Planned) != 1 {
		t.Fatalf("expected 1 planned, got %d", len(plan.Planned))
	}

	pu := plan.Planned[0]
	if pu.Hash == nil {
		t.Fatal("expected hash to be computed")
	}
	if pu.Hash.Algorithm != "md5" {
		t.Errorf("expected md5, got %s", pu.Hash.Algorithm)
	}
	if len(pu.Hash.Value) != 32 {
		t.Errorf("expected 32 char hash, got %d", len(pu.Hash.Value))
	}
	// Should include checksum tag
	found := slices.Contains(pu.Tags, "checksum:md5="+pu.Hash.Value)
	if !found {
		t.Error("expected checksum tag")
	}
}

func TestBuildPlanNoDedupe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.jpg")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	files := []LocalFile{
		{Path: path, Name: "test.jpg", Ext: "jpg", Size: 5},
	}

	plan, err := BuildPlan(files, &PlanOptions{Dedupe: "none"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(plan.Planned) != 1 {
		t.Fatalf("expected 1 planned, got %d", len(plan.Planned))
	}

	if plan.Planned[0].Hash != nil {
		t.Error("expected no hash when dedupe=none")
	}
}

func TestBuildPlanChecksumParallelOrder(t *testing.T) {
	dir := t.TempDir()
	files := make([]LocalFile, 0, 12)
	for i := range 12 {
		path := filepath.Join(dir, string(rune('l'-i))+".jpg")
		if err := os.WriteFile(path, []byte{byte(i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, LocalFile{Path: path, Name: filepath.Base(path), Ext: "jpg", Size: 1})
	}

	opts := &PlanOptions{Dedupe: "checksum", Hash: "md5", Tags: []string{"vacation"}}
	plan, err := BuildPlan(files, opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Planned) != len(files) {
		t.Fatalf("expected %d planned, got %d", len(files), len(plan.Planned))
	}
	for i, pu := range plan.Planned {
		if pu.LocalPath != files[i].Path {
			t.Fatalf("planned order mismatch at %d: %q != %q", i, pu.LocalPath, files[i].Path)
		}
		if len(pu.Tags) != 2 {
			t.Errorf("expected 2 tags, got %d", len(pu.Tags))
		}
	}
	if len(opts.Tags) != 1 {
		t.Errorf("expected input tags to remain unchanged, got %d", len(opts.Tags))
	}
}

func BenchmarkBuildPlanChecksum(b *testing.B) {
	dir := b.TempDir()
	data := bytes.Repeat([]byte("benchmark-data"), 16384)
	files := make([]LocalFile, 0, 16)
	for i := range 16 {
		path := filepath.Join(dir, string(rune('a'+i))+".jpg")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			b.Fatal(err)
		}
		files = append(files, LocalFile{Path: path, Name: filepath.Base(path), Ext: "jpg", Size: int64(len(data))})
	}
	opts := &PlanOptions{Dedupe: "checksum", Hash: "md5", Tags: []string{"vacation"}}
	b.ResetTimer()
	for b.Loop() {
		if _, err := BuildPlan(files, opts); err != nil {
			b.Fatal(err)
		}
	}
}
