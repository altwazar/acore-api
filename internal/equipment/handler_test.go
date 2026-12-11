package equipment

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
	"github.com/altwazar/acore-api/internal/characters"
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

func TestHandlerEquipmentJSONContract(t *testing.T) {
	repo := &fakeRepository{
		owner: Owner{ID: 2507, Name: "Keles"}, found: true,
		items: []ItemRow{helmRow()},
	}

	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/2507/equipment?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	body := decodeBody(t, w)
	require.Contains(t, body, "data")
	require.Contains(t, body, "meta")

	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Locale: "ruRU"}, meta)

	var data struct {
		CharacterID   int                          `json:"characterId"`
		CharacterName string                       `json:"characterName"`
		Items         []map[string]json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body["data"], &data))
	assert.Equal(t, 2507, data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	require.Len(t, data.Items, 1)

	item := data.Items[0]
	for _, key := range []string{
		"slot", "slotName", "itemGuid", "itemEntry", "name", "icon",
		"quality", "qualityName", "invType", "invTypeName",
		"itemClass", "itemClassName", "itemSubclass", "itemSubclassName",
		"itemLevel", "requiredLevel", "durabilityCurrent", "durabilityMax",
		"armor", "block", "stats", "sockets", "socketBonus",
	} {
		assert.Containsf(t, item, key, "the contract key %s is present", key)
	}
	// What the helm does not have is absent, not null (AGENTS.md).
	for _, key := range []string{"containerSlots", "delay", "damages", "enchant", "randomProperty", "set"} {
		assert.NotContainsf(t, item, key, "%s is absent for an item without it", key)
	}

	assert.JSONEq(t, "0", string(item["slot"]))
	assert.JSONEq(t, `"Head"`, string(item["slotName"]))
	assert.JSONEq(t, `"Шлем Гумберта"`, string(item["name"]))
	assert.JSONEq(t, `"inv_helmet_20"`, string(item["icon"]))
	assert.JSONEq(t, `{"id": 2895, "name": "+4 Stamina"}`, string(item["socketBonus"]))
	assert.JSONEq(t, `[{"color": 2, "colorName": "Red"}, {"color": 4, "colorName": "Yellow"}]`, string(item["sockets"]))
}

// The by-name route answers through the same pipeline and keeps the name as typed.
func TestHandlerEquipmentByName(t *testing.T) {
	repo := &fakeRepository{
		owner: Owner{ID: 2507, Name: "Keles"}, found: true,
		items: []ItemRow{helmRow()},
	}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/by-name/keles/equipment")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "keles", repo.lastGetName)

	var meta Meta
	body := decodeBody(t, w)
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, "enUS", meta.Locale, "no ?locale= means the configured default")
}

// A character wearing nothing answers an empty list, not an error and not a missing
// field.
func TestHandlerEmptyEquipment(t *testing.T) {
	repo := &fakeRepository{owner: Owner{ID: 7, Name: "Fresh"}, found: true}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/7/equipment")
	require.Equal(t, http.StatusOK, w.Code)

	var data map[string]json.RawMessage
	body := decodeBody(t, w)
	require.NoError(t, json.Unmarshal(body["data"], &data))
	require.Contains(t, data, "items")
	assert.JSONEq(t, "[]", string(data["items"]), "items is an empty array, never null")
}

func TestHandlerRejectsBadRequests(t *testing.T) {
	repo := &fakeRepository{err: errors.New("the request must not reach the database")}
	r := handlerRouter(repo, "enUS")

	for _, target := range []string{
		"/api/v1/characters/abc/equipment",
		"/api/v1/characters/0/equipment",
		"/api/v1/characters/-5/equipment",
		"/api/v1/characters/by-name/Kel3/equipment",
		"/api/v1/characters/by-name/%D0%96%D0%BE%D1%80%D0%B0/equipment",
		"/api/v1/characters/2507/equipment?locale=xxYY",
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
	w := getRoute(r, "/api/v1/characters/999999/equipment")
	require.Equal(t, http.StatusNotFound, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, "Character with id 999999 not found", problem.Detail)

	w = getRoute(r, "/api/v1/characters/by-name/Nobody/equipment")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, "Character named Nobody not found", problem.Detail)

	broken := handlerRouter(&fakeRepository{owner: Owner{ID: 1}, found: true, itemsErr: errors.New("database is down")}, "enUS")
	w = getRoute(broken, "/api/v1/characters/1/equipment")
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", problem.Detail, "the client-facing text is English")
	assert.NotRegexp(t, "database", problem.Detail, "the internal error never reaches the client")
}

// The equipment routes hang off the characters routes; gin's tree must keep both
// features mounted at once, which is exactly how app.go wires them. The characters
// handler here never runs a query - mounting it is the point of the test.
func TestRoutesCoexistWithCharacterRoutes(t *testing.T) {
	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	characters.NewHandler(
		characters.NewService(characters.NewSQLCRepository(gendbcharacters.New(nil))),
		"enUS", testLogger(),
	).Register(r)
	NewHandler(NewService(&fakeRepository{
		owner: Owner{ID: 2507, Name: "Keles"}, found: true,
	}), "enUS", testLogger()).Register(r)

	w := getRoute(r, "/api/v1/characters/2507/equipment")
	require.Equal(t, http.StatusOK, w.Code)
	w = getRoute(r, "/api/v1/characters/by-name/Keles/equipment")
	require.Equal(t, http.StatusOK, w.Code)
}
