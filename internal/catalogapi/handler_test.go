package catalogapi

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

// handlerRouter mounts the feature the way app.go does, so the tests check the same
// routes the contract promises.
func handlerRouter(defaultLocale string) *gin.Engine {
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	r := httpx.NewRouter(httpx.Options{Logger: logger})
	NewHandler(NewService(), defaultLocale).Register(r)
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

// The lists are the ones recorded in discovery/endpoint/api/v1/characters/README.md:
// ten playable races (1..11 without 9), ten classes (1..11 without 10), two genders.
// The order must be by code ascending - the map behind the dictionary is unordered.
func TestHandlerRacesJSONContract(t *testing.T) {
	w := getRoute(handlerRouter("enUS"), PathRaces)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	body := decodeBody(t, w)
	require.Contains(t, body, "data")
	require.Contains(t, body, "meta")

	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Total: 10, Locale: "enUS"}, meta)

	var entries []RaceDTO
	require.NoError(t, json.Unmarshal(body["data"], &entries))
	require.Len(t, entries, 10)
	assert.Equal(t, RaceDTO{Code: 1, Name: "Human", Faction: "Alliance"}, entries[0])
	assert.Equal(t, RaceDTO{Code: 4, Name: "NightElf", Faction: "Alliance"}, entries[3])
	assert.Equal(t, RaceDTO{Code: 10, Name: "BloodElf", Faction: "Horde"}, entries[8])
	assert.Equal(t, RaceDTO{Code: 11, Name: "Draenei", Faction: "Alliance"}, entries[9])

	for i := 1; i < len(entries); i++ {
		assert.Less(t, entries[i-1].Code, entries[i].Code, "entries are sorted by code")
	}
	for _, code := range []int{9, 12} {
		for _, e := range entries {
			assert.NotEqual(t, code, e.Code, "NPC race %d is not in the reference list", code)
		}
	}
}

func TestHandlerClassesAndGenders(t *testing.T) {
	r := handlerRouter("enUS")

	w := getRoute(r, PathClasses)
	require.Equal(t, http.StatusOK, w.Code)
	var classEntries []EntryDTO
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["data"], &classEntries))
	require.Len(t, classEntries, 10)
	assert.Equal(t, EntryDTO{Code: 1, Name: "Warrior"}, classEntries[0])
	assert.Equal(t, EntryDTO{Code: 6, Name: "DeathKnight"}, classEntries[5])
	for _, e := range classEntries {
		assert.NotEqual(t, 10, e.Code, "class 10 is unused in WotLK and not in the list")
	}

	w = getRoute(r, PathGenders)
	require.Equal(t, http.StatusOK, w.Code)
	body := decodeBody(t, w)
	var genderEntries []EntryDTO
	require.NoError(t, json.Unmarshal(body["data"], &genderEntries))
	assert.Equal(t, []EntryDTO{{Code: 0, Name: "Male"}, {Code: 1, Name: "Female"}}, genderEntries)

	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Total: 2, Locale: "enUS"}, meta)
}

// The equipment dictionaries of stage 9: twenty slots and the full INVTYPE_* range,
// the same code/name shape as the other plain dictionaries.
func TestHandlerEquipmentDictionaries(t *testing.T) {
	r := handlerRouter("enUS")

	w := getRoute(r, PathEquipmentSlots)
	require.Equal(t, http.StatusOK, w.Code)
	body := decodeBody(t, w)
	var slots []EntryDTO
	require.NoError(t, json.Unmarshal(body["data"], &slots))
	require.Len(t, slots, 20)
	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Total: 20, Locale: "enUS"}, meta)
	assert.Equal(t, EntryDTO{Code: 0, Name: "Head"}, slots[0])
	assert.Equal(t, EntryDTO{Code: 14, Name: "Back"}, slots[14])
	assert.Equal(t, EntryDTO{Code: 19, Name: "Bag1"}, slots[19])

	w = getRoute(r, PathInventoryTypes+"?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	body = decodeBody(t, w)
	var types []EntryDTO
	require.NoError(t, json.Unmarshal(body["data"], &types))
	require.Len(t, types, 29)
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Total: 29, Locale: "ruRU"}, meta)
	assert.Equal(t, EntryDTO{Code: 0, Name: "NonEquip"}, types[0])
	assert.Equal(t, EntryDTO{Code: 27, Name: "Quiver"}, types[27])
	assert.Equal(t, EntryDTO{Code: 28, Name: "Relic"}, types[28])
}

func TestHandlerLocale(t *testing.T) {
	// A valid locale only changes the meta echo: the names stay dictionary keys.
	w := getRoute(handlerRouter("enUS"), PathRaces+"?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	var meta Meta
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["meta"], &meta))
	assert.Equal(t, "ruRU", meta.Locale)

	// The config default is echoed when ?locale= is absent.
	w = getRoute(handlerRouter("ruRU"), PathClasses)
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["meta"], &meta))
	assert.Equal(t, "ruRU", meta.Locale)

	// An unknown locale is rejected like everywhere else.
	w = getRoute(handlerRouter("enUS"), PathGenders+"?locale=xxYY")
	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, http.StatusBadRequest, problem.Status)
	assert.NotEmpty(t, problem.Detail, "the detail names the rejected parameter in English")
	assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", problem.Detail, "detail never carries the Cyrillic that belongs to game data")
}

func TestHandlerUnknownCatalogRouteIsProblem(t *testing.T) {
	w := getRoute(handlerRouter("enUS"), "/api/v1/catalog/factions")
	assert.Equal(t, http.StatusNotFound, w.Code)
}
