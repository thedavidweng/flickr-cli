package flickr

import (
	"context"
	"fmt"
	"sync"
)

// PageInfo holds pagination metadata from a Flickr response.
type PageInfo struct {
	Page    int `json:"page"`
	Pages   int `json:"pages"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

// PageResult holds a single page of results.
type PageResult[T any] struct {
	Info  PageInfo
	Items []T
}

// PageFetcher is a function that fetches a single page of results.
type PageFetcher[T any] func(ctx context.Context, page, perPage int) (PageResult[T], error)

// Walker iterates through paginated Flickr API results in page order.
type Walker[T any] struct {
	ctx      context.Context
	fetch    PageFetcher[T]
	perPage  int
	prefetch int
	errMu    sync.RWMutex
	err      error
}

// NewWalker creates a Walker that lazily paginates through results.
func NewWalker[T any](ctx context.Context, perPage int, fetch PageFetcher[T]) *Walker[T] {
	return &Walker[T]{
		ctx:      ctx,
		fetch:    fetch,
		perPage:  perPage,
		prefetch: 2,
	}
}

// WithPrefetch sets how many pages beyond the next page are fetched ahead.
func (w *Walker[T]) WithPrefetch(n int) *Walker[T] {
	w.prefetch = max(n, 0)
	return w
}

// Items returns a channel that yields items in page order.
func (w *Walker[T]) Items() <-chan T {
	ch := make(chan T, max(w.perPage, 1))
	go func() {
		defer close(ch)
		fetchCtx, cancel := context.WithCancel(w.ctx)
		defer cancel()

		type outcome struct {
			result PageResult[T]
			err    error
		}

		pending := make(map[int]<-chan outcome)
		totalPages := 0
		lastScheduled := 1

		schedule := func(page int) {
			resultCh := make(chan outcome, 1)
			pending[page] = resultCh
			go func() {
				result, err := w.fetch(fetchCtx, page, w.perPage)
				resultCh <- outcome{result: result, err: err}
			}()
		}
		scheduleAhead := func(current int) {
			if w.prefetch == 0 || totalPages <= 1 {
				return
			}
			limit := min(current+w.prefetch+1, totalPages)
			if lastScheduled < current {
				lastScheduled = current
			}
			for lastScheduled < limit {
				lastScheduled++
				schedule(lastScheduled)
			}
		}
		fetchPage := func(page int) (PageResult[T], error) {
			if err := w.ctx.Err(); err != nil {
				return PageResult[T]{}, err
			}
			if resultCh, ok := pending[page]; ok {
				delete(pending, page)
				select {
				case result := <-resultCh:
					return result.result, result.err
				case <-fetchCtx.Done():
					return PageResult[T]{}, fetchCtx.Err()
				}
			}
			return w.fetch(fetchCtx, page, w.perPage)
		}
		setFetchErr := func(page int, err error) {
			if ctxErr := w.ctx.Err(); ctxErr != nil {
				w.setErr(ctxErr)
				return
			}
			w.setErr(fmt.Errorf("fetching page %d: %w", page, err))
		}

		result, err := fetchPage(1)
		if err != nil {
			setFetchErr(1, err)
			return
		}

		for page := 1; ; {
			if err := w.ctx.Err(); err != nil {
				w.setErr(err)
				return
			}
			totalPages = result.Info.Pages
			scheduleAhead(page)
			for _, item := range result.Items {
				if err := w.ctx.Err(); err != nil {
					w.setErr(err)
					return
				}
				select {
				case ch <- item:
				case <-w.ctx.Done():
					w.setErr(w.ctx.Err())
					return
				}
			}
			if len(result.Items) == 0 || page >= totalPages {
				return
			}

			page++
			result, err = fetchPage(page)
			if err != nil {
				setFetchErr(page, err)
				return
			}
		}
	}()
	return ch
}

func (w *Walker[T]) setErr(err error) {
	w.errMu.Lock()
	defer w.errMu.Unlock()
	if w.err == nil {
		w.err = err
	}
}

// Err returns the first error encountered during iteration, if any.
func (w *Walker[T]) Err() error {
	w.errMu.RLock()
	defer w.errMu.RUnlock()
	return w.err
}
