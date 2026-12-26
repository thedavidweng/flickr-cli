package flickr

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWalkerSinglePage(t *testing.T) {
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[string], error) {
		return PageResult[string]{
			Info:  PageInfo{Page: 1, Pages: 1, PerPage: perPage},
			Items: []string{"a", "b", "c"},
		}, nil
	}

	w := NewWalker(context.Background(), 100, fetcher)
	var got []string
	for item := range w.Items() {
		got = append(got, item)
	}
	if err := w.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 items, got %d", len(got))
	}
	if got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Errorf("unexpected items: %v", got)
	}
}

func TestWalkerMultiplePages(t *testing.T) {
	var mu sync.Mutex
	fetchedPages := make(map[int]bool)
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[int], error) {
		mu.Lock()
		fetchedPages[page] = true
		mu.Unlock()
		switch page {
		case 1:
			return PageResult[int]{
				Info:  PageInfo{Page: 1, Pages: 3, PerPage: perPage},
				Items: []int{1, 2},
			}, nil
		case 2:
			return PageResult[int]{
				Info:  PageInfo{Page: 2, Pages: 3, PerPage: perPage},
				Items: []int{3, 4},
			}, nil
		case 3:
			return PageResult[int]{
				Info:  PageInfo{Page: 3, Pages: 3, PerPage: perPage},
				Items: []int{5, 6},
			}, nil
		default:
			return PageResult[int]{
				Info: PageInfo{Page: page, Pages: 3, PerPage: perPage},
			}, nil
		}
	}

	w := NewWalker(context.Background(), 2, fetcher)
	var got []int
	for item := range w.Items() {
		got = append(got, item)
	}
	if err := w.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 6 {
		t.Fatalf("expected 6 items, got %d: %v", len(got), got)
	}
	for i, v := range got {
		if v != i+1 {
			t.Errorf("item %d: expected %d, got %d", i, i+1, v)
		}
	}

	// Verify all 3 pages were fetched.
	mu.Lock()
	defer mu.Unlock()
	for p := 1; p <= 3; p++ {
		if !fetchedPages[p] {
			t.Errorf("page %d should have been fetched", p)
		}
	}
}

func TestWalkerPrefetchOverlapsAndPreservesOrder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	var started atomic.Int32
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[int], error) {
		if page > 1 {
			started.Add(1)
			select {
			case <-release:
			case <-ctx.Done():
				return PageResult[int]{}, ctx.Err()
			}
		}
		return PageResult[int]{
			Info:  PageInfo{Page: page, Pages: 4, PerPage: perPage, Total: 4},
			Items: []int{page},
		}, nil
	}

	w := NewWalker(ctx, 1, fetcher)
	items := w.Items()
	if got := <-items; got != 1 {
		t.Fatalf("expected first item 1, got %d", got)
	}
	deadline := time.After(500 * time.Millisecond)
	for started.Load() < 2 {
		select {
		case <-deadline:
			t.Fatalf("expected at least 2 prefetched pages, got %d", started.Load())
		default:
			runtime.Gosched()
		}
	}
	close(release)

	for want := 2; want <= 4; want++ {
		if got := <-items; got != want {
			t.Fatalf("expected item %d, got %d", want, got)
		}
	}
	if _, ok := <-items; ok {
		t.Fatal("expected item channel to close")
	}
	if err := w.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWalkerEmptyResult(t *testing.T) {
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[string], error) {
		return PageResult[string]{
			Info: PageInfo{Page: 1, Pages: 0, PerPage: perPage},
		}, nil
	}

	w := NewWalker(context.Background(), 100, fetcher)
	var count int
	for range w.Items() {
		count++
	}
	if err := w.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 items, got %d", count)
	}
}

func TestWalkerFetcherError(t *testing.T) {
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[int], error) {
		if page == 1 {
			return PageResult[int]{
				Info:  PageInfo{Page: 1, Pages: 2, PerPage: perPage},
				Items: []int{1, 2},
			}, nil
		}
		return PageResult[int]{}, errors.New("network timeout")
	}

	w := NewWalker(context.Background(), 100, fetcher)
	var got []int
	for item := range w.Items() {
		got = append(got, item)
	}
	err := w.Err()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fetching page 2") {
		t.Errorf("error %q should contain 'fetching page 2'", err.Error())
	}
	if len(got) != 2 {
		t.Errorf("expected 2 partial items, got %d", len(got))
	}
}

func TestWalkerContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	fetcher := func(ctx context.Context, page, perPage int) (PageResult[int], error) {
		return PageResult[int]{
			Info:  PageInfo{Page: page, Pages: 3, PerPage: perPage},
			Items: []int{10, 20, 30, 40, 50, 60, 70, 80, 90, 100},
		}, nil
	}

	w := NewWalker(ctx, 5, fetcher)
	ch := w.Items()

	// Consume one item, then cancel.
	<-ch
	cancel()

	// Give the walker goroutine a chance to detect ctx.Done() before we
	// start draining. Without this, the drain may read from ch fast enough
	// that the walker successfully sends instead of picking ctx.Done().
	runtime.Gosched()

	for range ch {
	}

	if w.Err() != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", w.Err())
	}
}

func TestWalkerManyItemsAcrossPages(t *testing.T) {
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[string], error) {
		switch page {
		case 1:
			return PageResult[string]{
				Info:  PageInfo{Page: 1, Pages: 3, PerPage: perPage},
				Items: []string{"a1", "a2"},
			}, nil
		case 2:
			return PageResult[string]{
				Info:  PageInfo{Page: 2, Pages: 3, PerPage: perPage},
				Items: []string{"b1", "b2"},
			}, nil
		case 3:
			return PageResult[string]{
				Info:  PageInfo{Page: 3, Pages: 3, PerPage: perPage},
				Items: []string{"c1", "c2"},
			}, nil
		default:
			return PageResult[string]{
				Info: PageInfo{Page: page, Pages: 3, PerPage: perPage},
			}, nil
		}
	}

	w := NewWalker(context.Background(), 2, fetcher)
	var got []string
	for item := range w.Items() {
		got = append(got, item)
	}
	if err := w.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := []string{"a1", "a2", "b1", "b2", "c1", "c2"}
	if len(got) != len(expected) {
		t.Fatalf("expected %d items, got %d", len(expected), len(got))
	}
	for i, v := range got {
		if v != expected[i] {
			t.Errorf("item %d: expected %q, got %q", i, expected[i], v)
		}
	}
}

func BenchmarkWalkerMultiPage(b *testing.B) {
	const (
		pageCount = 10
		perPage   = 100
		latency   = 2 * time.Millisecond
	)
	pageItems := make([][]int, pageCount+1)
	for page := 1; page <= pageCount; page++ {
		pageItems[page] = make([]int, perPage)
		for i := range pageItems[page] {
			pageItems[page][i] = (page-1)*perPage + i
		}
	}
	fetcher := func(ctx context.Context, page, perPage int) (PageResult[int], error) {
		timer := time.NewTimer(latency)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return PageResult[int]{}, ctx.Err()
		}
		return PageResult[int]{
			Info:  PageInfo{Page: page, Pages: pageCount, PerPage: perPage, Total: pageCount * perPage},
			Items: pageItems[page],
		}, nil
	}

	b.ReportAllocs()
	for b.Loop() {
		w := NewWalker(context.Background(), perPage, fetcher)
		count := 0
		for range w.Items() {
			count++
		}
		if err := w.Err(); err != nil {
			b.Fatalf("Walker: %v", err)
		}
		if count != pageCount*perPage {
			b.Fatalf("expected %d items, got %d", pageCount*perPage, count)
		}
	}
}
