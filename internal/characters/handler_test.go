package characters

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

	"github.com/altwazar/acore-api/internal/catalog"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

// handlerRouter mounts the feature the way app.go does, so the test checks the same
// route the contract promises.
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

func TestHandlerListJSONContract(t *testing.T) {
	repo := &fakeRepository{
		total: 51,
		rows: []Row{
			{ID: 2507, Name: "Keles", Level: 31, Gender: 1, Race: 4, Class: 11, GuildID: 21, GuildName: "Restless Fools", HasGuild: true, IsBot: false},
			{ID: 2501, Name: "Newbie", Level: 1, Gender: 0, Race: 2, Class: 4, HasGuild: false, IsBot: true},
		},
	}

	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters?perPage=2&sort=level&order=desc&locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	body := decodeBody(t, w)
	require.Contains(t, body, "data")
	require.Contains(t, body, "meta")

	var meta httpx.ListMeta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, httpx.ListMeta{Page: 1, PerPage: 2, Total: 51, Locale: "ruRU", Sort: "level", Order: "desc"}, meta)

	var cards []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body["data"], &cards))
	require.Len(t, cards, 2)

	// The card keys of the contract, guild present on the first row only.
	for _, key := range []string{"id", "name", "level", "gender", "genderName", "race", "raceName", "faction", "class", "className", "isBot", "guild"} {
		assert.Contains(t, cards[0], key)
	}
	assert.NotContains(t, cards[1], "guild", "a guild-less card omits the field, it is not null")

	card := cards[0]
	guildRaw := card["guild"]
	var guild map[string]any
	require.NoError(t, json.Unmarshal(guildRaw, &guild))
	assert.Equal(t, map[string]any{"id": float64(21), "name": "Restless Fools"}, guild)

	assert.JSONEq(t, "2507", string(card["id"]))
	assert.JSONEq(t, `"Keles"`, string(card["name"]))
	assert.JSONEq(t, `"NightElf"`, string(card["raceName"]))
	assert.JSONEq(t, `"Alliance"`, string(card["faction"]))
	assert.JSONEq(t, `"Druid"`, string(card["className"]))
	assert.JSONEq(t, `"Female"`, string(card["genderName"]))
	assert.JSONEq(t, "false", string(card["isBot"]))
}

func TestHandlerRejectsBadParametersWithProblem(t *testing.T) {
	repo := &fakeRepository{err: errors.New("the request must not reach the database")}
	r := handlerRouter(repo, "enUS")

	for _, target := range []string{
		"/api/v1/characters?race=22",
		"/api/v1/characters?perPage=101",
		"/api/v1/characters?sort=faction",
		"/api/v1/characters?order=DESC",
		"/api/v1/characters?locale=xxYY",
		"/api/v1/characters?isBot=yes",
		"/api/v1/characters?faction=alliance",
		"/api/v1/characters?name=%20",
		"/api/v1/characters?guildName=%20",
	} {
		w := getRoute(r, target)
		require.Equalf(t, http.StatusBadRequest, w.Code, "target %s", target)
		assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

		var problem httpx.Problem
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
		assert.Equal(t, http.StatusBadRequest, problem.Status)
		assert.NotEmpty(t, problem.Detail, "the detail names the rejected parameter in English")
		assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", problem.Detail, "detail never carries the Cyrillic that belongs to game data")
	}
	assert.Zero(t, repo.calls, "a rejected request never reaches the data layer")
}

// A percent-encoded wildcard is a character of the term, not an operator: over HTTP
// ?name=%25 and ?guildName=%25 are the term "%", they are accepted and reach the data layer
// as such. The empty answer of that search is the job of the LIKE escaping in
// repository.go, which the integration tests measure against the real database.
func TestHandlerSearchWildcardsAreTheTerm(t *testing.T) {
	repo := &fakeRepository{total: 0}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters?name=%25")
	require.Equal(t, http.StatusOK, w.Code)

	require.NotNil(t, repo.lastF.Name)
	assert.Equal(t, "%", *repo.lastF.Name, "the character search term")

	repo = &fakeRepository{total: 0}
	w = getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters?guildName=%25")
	require.Equal(t, http.StatusOK, w.Code)

	require.NotNil(t, repo.lastF.GuildName)
	assert.Equal(t, "%", *repo.lastF.GuildName, "the guild search term travels the same way")
}

// The faction filter travels over HTTP the same way: the parameter name is exactly the field
// name of the response, so ?faction=Horde is the faction the cards of the answer carry.
func TestHandlerFactionFilterReachesTheService(t *testing.T) {
	repo := &fakeRepository{total: 36}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters?faction=Horde")
	require.Equal(t, http.StatusOK, w.Code)

	require.NotNil(t, repo.lastF.Faction)
	assert.Equal(t, catalog.FactionHorde, *repo.lastF.Faction)
}

// A query parameter the route does not know is not an error: the answer stays filtered by the
// parameters it does know. A typo in a filter name must not break a client, and a filter may
// appear later without breaking an older client (the same rule the allowlist of filters is
// built on, stated in the intro of openapi.yaml).
func TestHandlerUnknownParameterIsIgnored(t *testing.T) {
	repo := &fakeRepository{total: 0}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters?id=abc&filter=name&sort=level&page=2")
	require.Equal(t, http.StatusOK, w.Code)

	var meta httpx.ListMeta
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["meta"], &meta))
	assert.Equal(t, 2, meta.Page, "the known page= is applied")
	assert.Equal(t, "level", meta.Sort, "the known sort= is applied")

	assert.Nil(t, repo.lastF.Name, "id= is neither the name filter nor an error")
	assert.Nil(t, repo.lastF.Class, "and the other filters stay unset")
}

func TestHandlerDefaultLocale(t *testing.T) {
	repo := &fakeRepository{total: 0}
	w := getRoute(handlerRouter(repo, "ruRU"), "/api/v1/characters")
	require.Equal(t, http.StatusOK, w.Code)

	var meta httpx.ListMeta
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["meta"], &meta))
	assert.Equal(t, "ruRU", meta.Locale, "the config default is echoed when ?locale= is absent")
	assert.Equal(t, 50, meta.PerPage)
}

func TestHandlerServiceErrorIs500WithoutDetails(t *testing.T) {
	repo := &fakeRepository{err: errors.New("access denied for user")}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters")

	require.Equal(t, http.StatusInternalServerError, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.NotContains(t, problem.Detail, "access denied", "the database error stays out of the response")
}

func TestHandlerUnknownRouteIsProblem(t *testing.T) {
	w := getRoute(handlerRouter(&fakeRepository{}, "enUS"), "/api/v1/character")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// The card route answers the object without a meta block, and the empty blocks are
// absent from the JSON rather than null: the contract says so and the frontend reads
// the absence as "this server has no such data".
func TestHandlerCardJSONContract(t *testing.T) {
	repo := richFake()
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/2507")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, int32(2507), repo.lastID, "the guid reaches the data layer as a number")

	body := decodeBody(t, w)
	require.Contains(t, body, "data")
	require.NotContains(t, body, "meta", "a single object is not a list")

	var raw map[string]any
	require.NoError(t, json.Unmarshal(body["data"], &raw))
	for _, key := range []string{"id", "name", "level", "race", "raceName", "faction",
		"creationDate", "online", "lastSeenAt", "timePlayedSeconds", "levelTimeSeconds",
		"moneyCopper", "pvp", "achievements", "guild", "arena", "skills", "talents",
		"hasSecondBuild", "activeSpec", "isBot"} {
		assert.Contains(t, raw, key)
	}
	assert.NotContains(t, raw, "botType", "the account has no playerbots_account_type row")
	assert.NotContains(t, raw, "botTypeName")

	var card Detail
	require.NoError(t, json.Unmarshal(body["data"], &card))
	assert.Equal(t, "Keles", card.Name)
	assert.Equal(t, "2026-03-26T14:28:44Z", card.CreationDate)
	assert.Equal(t, int64(134289), card.MoneyCopper)
	assert.Len(t, card.Arena.Teams, 3)
}

// The by-name route is a sibling of the guid route, and the name arrives as typed: the
// case folding is the query's job.
func TestHandlerCardByName(t *testing.T) {
	repo := richFake()
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/by-name/KeLeS")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "KeLeS", repo.lastName)

	body := decodeBody(t, w)
	var card Detail
	require.NoError(t, json.Unmarshal(body["data"], &card))
	assert.Equal(t, int32(2507), card.ID, "the name lookup answers the same card as the guid one")
}

func TestHandlerCardBadRequests(t *testing.T) {
	repo := &fakeRepository{cardOK: true}
	r := handlerRouter(repo, "enUS")

	for _, target := range []string{
		"/api/v1/characters/abc",
		"/api/v1/characters/0",
		"/api/v1/characters/-5",
		"/api/v1/characters/by-name/Keles1",
		"/api/v1/characters/by-name/Kel-es",
		"/api/v1/characters/by-name/%D0%9A%D0%B5%D0%BB%D0%B5%D1%81",
		"/api/v1/characters/by-name/IllidanStormragex",
	} {
		w := getRoute(r, target)
		require.Equal(t, http.StatusBadRequest, w.Code, target)
		require.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"), target)

		var problem httpx.Problem
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
		assert.Equal(t, 400, problem.Status)
		assert.NotEmpty(t, problem.Detail, "%s names the rejected value in English", target)
	}
	assert.Zero(t, repo.calls, "a rejected request never reaches the data layer")
}

func TestHandlerCardNotFound(t *testing.T) {
	repo := &fakeRepository{cardOK: false}
	r := handlerRouter(repo, "enUS")

	w := getRoute(r, "/api/v1/characters/999999")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Contains(t, problem.Detail, "999999")
	assert.Equal(t, "/api/v1/characters/999999", problem.Instance)

	w = getRoute(r, "/api/v1/characters/by-name/Nope")
	require.Equal(t, http.StatusNotFound, w.Code)
	problem = httpx.Problem{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Contains(t, problem.Detail, "Nope")
}

func TestHandlerCardErrorIs500WithoutDetails(t *testing.T) {
	repo := &fakeRepository{err: errors.New("access denied for user")}
	w := getRoute(handlerRouter(repo, "enUS"), "/api/v1/characters/2507")

	require.Equal(t, http.StatusInternalServerError, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.NotContains(t, problem.Detail, "access denied", "the database error stays out of the response")
}
