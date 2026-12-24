package courier

import (
	"context"
	"maps"
	"net/url"
)

// Page is one page of a list.
type Page[T any] struct {
	Items []T `json:"items"`
	// Page says where you are. NextCursor is nil on the last page.
	Page PageInfo `json:"page"`
}

// List is what a list method gives. Use it in one of two ways:
//
//	jobs := client.ListJobs(ctx, nil) // every item, page after page
//	for jobs.Next() {
//		job := jobs.Item()
//	}
//	if err := jobs.Err(); err != nil {
//		return err
//	}
//
//	page, err := client.ListJobs(ctx, nil).Page() // one page
//
// Nothing is sent until you do one of them. A list keeps the context of the
// method that made it. Use one list from one goroutine.
type List[T any] struct {
	ctx     context.Context
	client  *CourierClient
	call    call
	options []RequestOption

	first  *Page[T]
	items  []T
	index  int
	cursor string
	loaded bool
	last   bool
	item   T
	err    error
}

func newList[T any](ctx context.Context, c *CourierClient, cl call, options []RequestOption) *List[T] {
	return &List[T]{ctx: ctx, client: c, call: cl, options: options}
}

// fetch loads one page: the filters, and cursor when it is not empty.
func (l *List[T]) fetch(cursor string) (Page[T], error) {
	cl := l.call
	if cursor != "" {
		query := url.Values{}
		maps.Copy(query, cl.query)
		query.Set("cursor", cursor)
		cl.query = query
	}
	return read[Page[T]](l.ctx, l.client, cl, l.options)
}

// Page is the first page: the one your filters' Cursor names, or the newest.
func (l *List[T]) Page() (Page[T], error) {
	if l.first == nil {
		page, err := l.fetch("")
		if err != nil {
			return Page[T]{}, err
		}
		l.first = &page
	}
	return *l.first, nil
}

// Next moves to the next item, and fetches the next page when you get there.
// It gives false at the end and on an error: check Err after the loop.
func (l *List[T]) Next() bool {
	for l.index >= len(l.items) {
		if l.err != nil || l.last {
			return false
		}
		var page Page[T]
		if l.loaded {
			page, l.err = l.fetch(l.cursor)
		} else {
			page, l.err = l.Page()
		}
		if l.err != nil {
			return false
		}
		l.loaded, l.items, l.index = true, page.Items, 0
		if next := page.Page.NextCursor; next != nil && *next != "" {
			l.cursor = *next
		} else {
			l.last = true
		}
	}
	l.item = l.items[l.index]
	l.index++
	return true
}

// Item is the item Next moved to.
func (l *List[T]) Item() T { return l.item }

// Err is why Next stopped early, or nil at the end of the list.
func (l *List[T]) Err() error { return l.err }
