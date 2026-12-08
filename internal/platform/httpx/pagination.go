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
			return Pagination{}, fmt.Errorf("parameter page must be a whole number counted from 1: %q", raw)
		}
		if n < 1 {
			return Pagination{}, fmt.Errorf("parameter page is counted from 1, got %d", n)
		}
		page = n
	}

	if raw := q.Get("perPage"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return Pagination{}, fmt.Errorf("parameter perPage must be a whole number: %q", raw)
		}
		if n < 1 || n > MaxPerPage {
			return Pagination{}, fmt.Errorf("parameter perPage must be from 1 to %d, got %d", MaxPerPage, n)
		}
		perPage = n
	}

	if perPage > 0 && page > (1<<31-1)/perPage {
		// The offset would overflow the int32 the driver sends to MySQL.
		return Pagination{}, errors.New("page is too large for this perPage")
	}

	return Pagination{Page: page, PerPage: perPage}, nil
}
