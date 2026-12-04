package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func envelopeRouter(data any, meta any) *gin.Engine {
	r := NewRouter(Options{Logger: quietLogger()})
	r.GET("/list", func(c *gin.Context) { OK(c, http.StatusOK, data, meta) })
	return r
}

func TestOKWritesTheDataMetaEnvelope(t *testing.T) {
	meta := ListMeta{Page: 2, PerPage: 20, Total: 51, Locale: "enUS", Sort: "id", Order: "asc"}
	w := get(envelopeRouter([]int{1, 2}, meta), "/list")

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	var body struct {
		Data []int    `json:"data"`
		Meta ListMeta `json:"meta"`
	}
	require.NoError(t, decodeJSON(w, &body))
	assert.Equal(t, []int{1, 2}, body.Data)
	assert.Equal(t, meta, body.Meta)

	// The meta keys are the ones AGENTS.md promises, in lowerCamelCase.
	var keys map[string]json.RawMessage
	require.NoError(t, decodeJSON(w, &keys))
	require.Contains(t, keys, "data")
	require.Contains(t, keys, "meta")
	var metaKeys map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(keys["meta"], &metaKeys))
	for _, key := range []string{"page", "perPage", "total", "locale", "sort", "order"} {
		assert.Contains(t, metaKeys, key)
	}
}

func TestOKOmitsNilMeta(t *testing.T) {
	w := get(envelopeRouter(gin.H{"status": "ok"}, nil), "/list")

	var keys map[string]json.RawMessage
	require.NoError(t, decodeJSON(w, &keys))
	require.Len(t, keys, 1)
	require.Contains(t, keys, "data")
}

func TestOKWithZeroStatusDefaultsTo200(t *testing.T) {
	w := httptest.NewRecorder()
	r := NewRouter(Options{Logger: quietLogger()})
	r.GET("/zero", func(c *gin.Context) { OK(c, 0, "x", nil) })
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/zero", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}
