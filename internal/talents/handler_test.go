package talents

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

	gendbcharacters "github.com/altwazar/acore-api/db/gen/characters"
	gendbequipment "github.com/altwazar/acore-api/db/gen/equipment"
	"github.com/altwazar/acore-api/internal/characters"
	"github.com/altwazar/acore-api/internal/equipment"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

// handlerRouter mounts the feature the way app.go does, so the test checks the same
// routes the contract promises.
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

func decodeBody(t *testing.T, w *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body
}

// TestHandlerTalentsJSONContract pins the answer shape on the dual-build fake: every
// contract key present, the shared row inside both builds, the active flag and
// activeSpec following the group columns.
func TestHandlerTalentsJSONContract(t *testing.T) {
	repo := &fakeRepository{owner: kelesOwner(), found: true, talents: kelesRows()}

	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/2507/talents?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	body := decodeBody(t, w)
	require.Contains(t, body, "data")
	require.Contains(t, body, "meta")

	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Locale: "ruRU"}, meta, "the locale is echoed, it selects no text here")

	var data Response
	require.NoError(t, json.Unmarshal(body["data"], &data))
	assert.Equal(t, int32(2507), data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	assert.Equal(t, 2, data.Class)
	assert.Equal(t, "Paladin", data.ClassName)
	assert.True(t, data.HasSecondBuild)
	require.NotNil(t, data.ActiveSpec)
	assert.Equal(t, 2, *data.ActiveSpec)
	require.Len(t, data.Specs, 2)

	// The raw JSON keys of the contract, not only the Go decode.
	var raw struct {
		Specs []struct {
			Spec   int  `json:"spec"`
			Active bool `json:"active"`
			Points int  `json:"points"`
			Trees  []struct {
				Tab     int                          `json:"tab"`
				Points  int                          `json:"points"`
				Talents []map[string]json.RawMessage `json:"talents"`
			} `json:"trees"`
		} `json:"specs"`
	}
	require.NoError(t, json.Unmarshal(body["data"], &raw))
	require.Len(t, raw.Specs, 2)
	require.NotEmpty(t, raw.Specs[0].Trees[0].Talents)
	talent := raw.Specs[0].Trees[0].Talents[0]
	for _, key := range []string{"talentId", "spellId", "rank", "maxRank"} {
		assert.Containsf(t, talent, key, "the contract key %s is present", key)
	}
	assert.JSONEq(t, "1432", string(talent["talentId"]))
	assert.JSONEq(t, "20208", string(talent["spellId"]))
	assert.JSONEq(t, "5", string(talent["rank"]))
	assert.JSONEq(t, "5", string(talent["maxRank"]))
}

// The by-name route answers through the same pipeline and keeps the name as typed.
func TestHandlerTalentsByName(t *testing.T) {
	repo := &fakeRepository{owner: kelesOwner(), found: true, talents: kelesRows()}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/by-name/keles/talents")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "keles", repo.lastGetNameS)

	var meta Meta
	body := decodeBody(t, w)
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, "enUS", meta.Locale, "no ?locale= means the configured default")
}

// A character that has learned nothing answers an empty specs array, not null.
func TestHandlerEmptyTalents(t *testing.T) {
	repo := &fakeRepository{owner: Owner{ID: 506, Name: "Fresh", Class: 1, TalentGroupsCount: 1}, found: true}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/506/talents")
	require.Equal(t, http.StatusOK, w.Code)

	var data map[string]json.RawMessage
	body := decodeBody(t, w)
	require.NoError(t, json.Unmarshal(body["data"], &data))
	require.Contains(t, data, "specs")
	assert.JSONEq(t, "[]", string(data["specs"]), "specs is an empty array, never null")
	assert.JSONEq(t, "false", string(data["hasSecondBuild"]))
	assert.NotContains(t, data, "activeSpec", "one talent group says nothing about an active one")
}

func TestHandlerRejectsBadRequests(t *testing.T) {
	repo := &fakeRepository{err: errors.New("the request must not reach the database")}
	r := handlerRouter(repo, "enUS")

	for _, target := range []string{
		"/api/v1/characters/abc/talents",
		"/api/v1/characters/0/talents",
		"/api/v1/characters/-5/talents",
		"/api/v1/characters/by-name/Kel3/talents",
		"/api/v1/characters/by-name/%D0%96%D0%BE%D1%80%D0%B0/talents",
		"/api/v1/characters/2507/talents?locale=xxYY",
	} {
		w := getRoute(r, target)
		require.Equalf(t, http.StatusBadRequest, w.Code, "target %s", target)
		assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

		var problem httpx.Problem
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
		assert.Equal(t, http.StatusBadRequest, problem.Status)
		// The detail is an English sentence around the rejected value; the value
		// itself is echoed as typed, exactly like the card routes do.
		assert.NotEmpty(t, problem.Detail)
	}
	assert.Zero(t, repo.calls, "a rejected request never reaches the data layer")
}

func TestHandlerNotFoundAndFailure(t *testing.T) {
	r := handlerRouter(&fakeRepository{found: false}, "enUS")
	w := getRoute(r, "/api/v1/characters/999999/talents")
	require.Equal(t, http.StatusNotFound, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, "Character with id 999999 not found", problem.Detail)

	w = getRoute(r, "/api/v1/characters/by-name/Nobody/talents")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, "Character named Nobody not found", problem.Detail)

	broken := handlerRouter(&fakeRepository{owner: Owner{ID: 1}, found: true, talentsErr: errors.New("database is down")}, "enUS")
	w = getRoute(broken, "/api/v1/characters/1/talents")
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", problem.Detail, "the client-facing text is English")
	assert.NotRegexp(t, "database", problem.Detail, "the internal error never reaches the client")
}

// The talents routes hang off the characters routes next to the equipment routes;
// gin's tree must keep all three features mounted at once, which is exactly how
// app.go wires them. The characters and equipment handlers here never run a query -
// mounting them is the point of the test.
func TestRoutesCoexistWithCharacterRoutes(t *testing.T) {
	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	characters.NewHandler(
		characters.NewService(characters.NewSQLCRepository(gendbcharacters.New(nil))),
		"enUS", testLogger(),
	).Register(r)
	equipment.NewHandler(
		equipment.NewService(equipment.NewSQLCRepository(gendbequipment.New(nil))),
		"enUS", testLogger(),
	).Register(r)
	NewHandler(NewService(&fakeRepository{
		owner: kelesOwner(), found: true, talents: kelesRows(),
	}), "enUS", testLogger()).Register(r)

	w := getRoute(r, "/api/v1/characters/2507/talents")
	require.Equal(t, http.StatusOK, w.Code)
	w = getRoute(r, "/api/v1/characters/by-name/Keles/talents")
	require.Equal(t, http.StatusOK, w.Code)
}
