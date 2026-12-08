package httpx

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePaginationDefaults(t *testing.T) {
	p, err := ParsePagination(url.Values{}, 50)
	require.NoError(t, err)
	assert.Equal(t, Pagination{Page: 1, PerPage: 50}, p)
	assert.Equal(t, 0, p.Offset())
}

func TestParsePaginationValues(t *testing.T) {
	q, err := url.ParseQuery("page=3&perPage=7")
	require.NoError(t, err)
	p, err := ParsePagination(q, 50)
	require.NoError(t, err)
	assert.Equal(t, Pagination{Page: 3, PerPage: 7}, p)
	assert.Equal(t, 14, p.Offset())

	// The documented ceiling is accepted exactly.
	q, err = url.ParseQuery("perPage=100")
	require.NoError(t, err)
	p, err = ParsePagination(q, 50)
	require.NoError(t, err)
	assert.Equal(t, 100, p.PerPage)
}

func TestParsePaginationRejectsBadValues(t *testing.T) {
	cases := []struct{ query, wantFragment string }{
		{"page=0", "counted from 1"},
		{"page=-2", "counted from 1"},
		{"page=abc", "must be a whole number"},
		{"perPage=0", "from 1 to 100"},
		{"perPage=101", "from 1 to 100"}, // not clamped: the ceiling is an error
		{"perPage=x", "must be a whole number"},
		{"page=99999999&perPage=100", "too large"},
	}
	for _, tc := range cases {
		q, err := url.ParseQuery(tc.query)
		require.NoError(t, err)
		_, err = ParsePagination(q, 50)
		require.Errorf(t, err, "query %q must be rejected", tc.query)
		assert.Contains(t, err.Error(), tc.wantFragment)
	}
}
