package guilds

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// handlerRouter mounts the feature the way app.go does, so the test checks the
// same route the contract promises.
func handlerRouter(repo Repository, defaultLocale string) *gin.Engine {
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	r := httpx.NewRouter(httpx.Options{Logger: logger})
	NewHandler(NewService(repo), defaultLocale, logger).Register(r)
	return r
}

func getRoute(r *gin.Engine, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func TestHandlerListJSONContract(t *testing.T) {
	repo := &fakeRepository{rows: []Row{
		{ID: 8, Name: "Apocalyptic Lament"},
		{ID: 6, Name: "Border Knights"},
		{ID: 4, Name: "Brotherhood of Twilight"},
	}}

	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/catalog/guilds?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	var body struct {
		Data []map[string]json.RawMessage `json:"data"`
		Meta Meta                         `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))

	assert.Equal(t, Meta{Total: 3, Locale: "ruRU"}, body.Meta)
	require.Len(t, body.Data, 3)
	for _, entry := range body.Data {
		// The entry is exactly the contract pair: no memberCount, no faction,
		// no emblem - those belong to the future guild card.
		assert.Len(t, entry, 2)
		assert.Contains(t, entry, "id")
		assert.Contains(t, entry, "name")
	}
	assert.JSONEq(t, "8", string(body.Data[0]["id"]))
	assert.JSONEq(t, `"Apocalyptic Lament"`, string(body.Data[0]["name"]))
}

// An empty directory is still an array with total 0, not null.
func TestHandlerEmptyDirectory(t *testing.T) {
	w := getRoute(handlerRouter(&fakeRepository{rows: nil}, "enUS"), "/api/v1/catalog/guilds")
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data []Guild `json:"data"`
		Meta Meta    `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.NotNil(t, body.Data)
	assert.Empty(t, body.Data)
	assert.Equal(t, 0, body.Meta.Total)
}

func TestHandlerDefaultLocale(t *testing.T) {
	w := getRoute(handlerRouter(&fakeRepository{}, "ruRU"), "/api/v1/catalog/guilds")
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Meta Meta `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "ruRU", body.Meta.Locale, "the config default is echoed when ?locale= is absent")
}

// The only parameter the directory takes is locale, and it is rejected like
// everywhere else: 400 problem+json with the ParseLocale detail, before the
// database is touched.
func TestHandlerRejectsBadLocale(t *testing.T) {
	repo := &fakeRepository{err: errFakeDB}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/catalog/guilds?locale=xxYY")

	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, http.StatusBadRequest, problem.Status)
	assert.NotEmpty(t, problem.Detail, "the detail names the rejected parameter in English")
	assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", problem.Detail, "detail never carries the Cyrillic that belongs to game data")
	assert.Zero(t, repo.calls, "a rejected request never reaches the data layer")
}

// Unlike the static dictionaries this one reads the database, so the 500 case
// exists; the database error stays out of the response.
func TestHandlerServiceErrorIs500WithoutDetails(t *testing.T) {
	w := getRoute(handlerRouter(&fakeRepository{err: errFakeDB}, "enUS"), "/api/v1/catalog/guilds")

	require.Equal(t, http.StatusInternalServerError, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.NotContains(t, problem.Detail, "1146", "the database error stays out of the response")
}
