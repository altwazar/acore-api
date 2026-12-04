package httpx

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLocale(t *testing.T) {
	loc, err := ParseLocale(url.Values{}, "enUS")
	require.NoError(t, err)
	assert.Equal(t, "enUS", loc, "no locale parameter falls back to the setting")

	q, err := url.ParseQuery("locale=ruRU")
	require.NoError(t, err)
	loc, err = ParseLocale(q, "enUS")
	require.NoError(t, err)
	assert.Equal(t, "ruRU", loc)

	q, err = url.ParseQuery("locale=xxYY")
	require.NoError(t, err)
	_, err = ParseLocale(q, "enUS")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ruRU", "the error lists the supported locales")
}
