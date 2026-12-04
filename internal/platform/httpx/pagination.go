package httpx

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// MaxPerPage is the list page size ceiling (AGENTS.md). It is enforced as an error,
// not by clamping: a client asking for 5000 gets a 400 and learns the contract
// instead of silently receiving something else.
const MaxPerPage = 100

// Pagination is a parsed page request. Page counts from 1.
type Pagination struct {
	Page    int
	PerPage int
}

// Offset is the SQL OFFSET of this page.
func (p Pagination) Offset() int { return (p.Page - 1) * p.PerPage }

// ParsePagination reads ?page= (from 1, default 1) and ?perPage= (1..MaxPerPage,
// default defPerPage). Anything malformed or out of range is an error with a
// human readable detail; the values never reach SQL as text.
func ParsePagination(q url.Values, defPerPage int) (Pagination, error) {
	page, perPage := 1, defPerPage

	if raw := q.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return Pagination{}, fmt.Errorf("параметр page должен быть целым числом от 1: %q", raw)
		}
		if n < 1 {
			return Pagination{}, fmt.Errorf("параметр page отсчитывается от 1, получено %d", n)
		}
		page = n
	}

	if raw := q.Get("perPage"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return Pagination{}, fmt.Errorf("параметр perPage должен быть целым числом: %q", raw)
		}
		if n < 1 || n > MaxPerPage {
			return Pagination{}, fmt.Errorf("параметр perPage должен быть от 1 до %d, получено %d", MaxPerPage, n)
		}
		perPage = n
	}

	if perPage > 0 && page > (1<<31-1)/perPage {
		// The offset would overflow the int32 the driver sends to MySQL.
		return Pagination{}, errors.New("page слишком большой для такой perPage")
	}

	return Pagination{Page: page, PerPage: perPage}, nil
}
