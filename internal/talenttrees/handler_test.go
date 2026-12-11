package talenttrees

import (
	"encoding/json"
	"errors"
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

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func handlerRouter(repo Repository, defaultLocale string) *gin.Engine {
	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	NewHandler(NewService(repo), defaultLocale, testLogger()).Register(r)
	return r
}

func getRoute(r *gin.Engine, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func TestHandlerTalentTreesJSONContract(t *testing.T) {
	repo := &fakeRepository{rows: paladinRows()}

	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/catalog/talent-trees?class=2&locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, int32(2), repo.lastClassMask, "the filter reaches the query as the class bit")
	assert.Equal(t, "ruRU", repo.lastLocale, "the locale reaches the query, where it selects the loc column")

	var body struct {
		Data []map[string]json.RawMessage `json:"data"`
		Meta Meta                         `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, Meta{Total: 2, Locale: "ruRU"}, body.Meta)
	require.Len(t, body.Data, 2)

	tree := body.Data[0]
	for _, key := range []string{"treeId", "class", "className", "tab", "name", "icon", "image", "talents"} {
		assert.Containsf(t, tree, key, "the contract key %s is present", key)
	}
	assert.JSONEq(t, "382", string(tree["treeId"]))
	assert.JSONEq(t, `"paladin_1"`, string(tree["image"]))

	var talents []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(tree["talents"], &talents))
	require.Len(t, talents, 2)
	node := talents[0]
	for _, key := range []string{"id", "name", "icon", "row", "col", "maxRank", "ranks"} {
		assert.Containsf(t, node, key, "the contract key %s is present", key)
	}
	// No prerequisite: requires is absent, not null (AGENTS.md).
	assert.NotContains(t, node, "requires")

	require.Len(t, talents, 2)
	shared := talents[1]
	require.Contains(t, shared, "requires")
	assert.JSONEq(t, `[{"talentId": 1431, "rank": 1}]`, string(shared["requires"]),
		"reqRank 0 is normalized to 1 in the answer")

	var ranks []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(node["ranks"], &ranks))
	require.Len(t, ranks, 1)
	for _, key := range []string{"rank", "spellId", "description"} {
		assert.Containsf(t, ranks[0], key, "the contract key %s is present", key)
	}
}

func TestHandlerEmptyCatalog(t *testing.T) {
	// class 10 parses, matches no tree, answers the empty array.
	w := getRoute(handlerRouter(&fakeRepository{}, "enUS"), "/api/v1/catalog/talent-trees?class=10")
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data []TreeDTO `json:"data"`
		Meta Meta      `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.NotNil(t, body.Data, "data is an empty array, never null")
	assert.Empty(t, body.Data)
	assert.Equal(t, Meta{Total: 0, Locale: "enUS"}, body.Meta)
}

func TestHandlerRejectsBadRequests(t *testing.T) {
	repo := &fakeRepository{err: errors.New("the request must not reach the database")}
	r := handlerRouter(repo, "enUS")

	for _, target := range []string{
		"/api/v1/catalog/talent-trees?class=0",
		"/api/v1/catalog/talent-trees?class=99",
		"/api/v1/catalog/talent-trees?class=abc",
		"/api/v1/catalog/talent-trees?locale=xxYY",
	} {
		w := getRoute(r, target)
		require.Equalf(t, http.StatusBadRequest, w.Code, "target %s", target)
		assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

		var problem httpx.Problem
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
		assert.Equal(t, http.StatusBadRequest, problem.Status)
		assert.NotEmpty(t, problem.Detail)
	}
	assert.Zero(t, repo.calls, "a rejected request never reaches the data layer")

	// An unknown parameter is ignored, not an error (AGENTS.md).
	w := getRoute(handlerRouter(&fakeRepository{}, "enUS"), "/api/v1/catalog/talent-trees?clas=2&bogus=1")
	require.Equal(t, http.StatusOK, w.Code)
}

func TestHandlerFailure(t *testing.T) {
	r := handlerRouter(&fakeRepository{err: errors.New("database is down")}, "enUS")
	w := getRoute(r, "/api/v1/catalog/talent-trees")
	require.Equal(t, http.StatusInternalServerError, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", problem.Detail, "the client-facing text is English")
	assert.NotRegexp(t, "database", problem.Detail, "the internal error never reaches the client")
}
