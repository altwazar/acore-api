package httpx

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSortField(t *testing.T) {
	allowed := []string{"id", "name", "level"}

	field, err := ParseSortField(url.Values{}, "id", allowed...)
	require.NoError(t, err)
	assert.Equal(t, "id", field, "no sort parameter falls back to the default field")

	q, err := url.ParseQuery("sort=level")
	require.NoError(t, err)
	field, err = ParseSortField(q, "id", allowed...)
	require.NoError(t, err)
	assert.Equal(t, "level", field)

	q, err = url.ParseQuery("sort=guildId")
	require.NoError(t, err)
	_, err = ParseSortField(q, "id", allowed...)
	require.Error(t, err, "a column outside the allowlist is rejected, not mapped")
	assert.Contains(t, err.Error(), "id, name, level")
}

func TestParseOrder(t *testing.T) {
	for query, want := range map[string]string{"": OrderAsc, "order=asc": OrderAsc, "order=desc": OrderDesc} {
		q, err := url.ParseQuery(query)
		require.NoError(t, err)
		order, err := ParseOrder(q)
		require.NoError(t, err)
		assert.Equal(t, want, order)
	}

	q, err := url.ParseQuery("order=DESC")
	require.NoError(t, err)
	_, err = ParseOrder(q)
	assert.Error(t, err, "the value is case sensitive: desc stays desc")
}
