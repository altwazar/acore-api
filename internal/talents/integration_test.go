package talents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendbcharacters "github.com/altwazar/acore-api/db/gen/characters"
	gendb "github.com/altwazar/acore-api/db/gen/talents"
	"github.com/altwazar/acore-api/internal/characters"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Integration tests run against the seeded test database (make testdb + make seed);
// without TEST_DB_HOST they skip, exactly like the other features' ones. The expected
// numbers are the fixture coverage written in testdata/seed/README.md and verified by
// discovery/endpoint/api/v1/talents/04-verify-fixtures.sql: 985 talent rows over the
// roster (978 real + 7 synthesized for 2507), the whole rank reference (2358 rows)
// and the tree reference (892 nodes) loaded.

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		t.Skip("TEST_DB_HOST is not set — the integration tests need make testdb and make seed")
	}
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "3307"
	}
	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "acore"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/?charset=utf8mb4&parseTime=true&timeout=5s&readTimeout=15s",
		user, os.Getenv("TEST_DB_PASSWORD"), host, port)

	pool, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, pool.PingContext(ctx))
	return pool
}

func integrationService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewSQLCRepository(gendb.New(integrationDB(t))))
}

// TestIntegrationTalentsKeles is the dual-build fixture: two builds over the three
// paladin trees, the points split 28/13 (04-verify-fixtures.sql, 5), the group
// columns answering hasSecondBuild/activeSpec, and the Blessing of Might pair -
// the same talent id learned at different ranks in the two builds.
func TestIntegrationTalentsKeles(t *testing.T) {
	svc := integrationService(t)

	data, found, err := svc.GetByID(t.Context(), 2507)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, int32(2507), data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	assert.Equal(t, 2, data.Class)
	assert.Equal(t, "Paladin", data.ClassName)
	assert.True(t, data.HasSecondBuild)
	require.NotNil(t, data.ActiveSpec)
	assert.Equal(t, 2, *data.ActiveSpec)

	require.Len(t, data.Specs, 2)
	first, second := data.Specs[0], data.Specs[1]

	assert.Equal(t, 1, first.Spec)
	assert.False(t, first.Active)
	assert.Equal(t, 28, first.Points)
	require.Len(t, first.Trees, 3)
	assert.Equal(t, []int{0, 1, 2}, []int{first.Trees[0].Tab, first.Trees[1].Tab, first.Trees[2].Tab})
	assert.Equal(t, []int{7, 5, 16}, []int{first.Trees[0].Points, first.Trees[1].Points, first.Trees[2].Points})

	assert.Equal(t, 2, second.Spec)
	assert.True(t, second.Active)
	assert.Equal(t, 13, second.Points)
	require.Len(t, second.Trees, 3)
	assert.Equal(t, []int{10, 2, 1}, []int{second.Trees[0].Points, second.Trees[1].Points, second.Trees[2].Points})

	// 16 stored rows: three of them carry specMask 3 and must appear in both builds,
	// so the two specs hold 19 talents over 16 distinct spells.
	learned := map[uint32]TalentDTO{}
	total := 0
	for _, spec := range data.Specs {
		inSpec := map[uint32]bool{}
		for _, tree := range spec.Trees {
			for _, talent := range tree.Talents {
				total++
				assert.Falsef(t, inSpec[talent.SpellID], "spell %d answered twice in build %d",
					talent.SpellID, spec.Spec)
				inSpec[talent.SpellID] = true
				learned[talent.SpellID] = talent
			}
		}
	}
	assert.Equal(t, 19, total, "16 rows, three of them shared")
	assert.Len(t, learned, 16)

	// Blessing of Might: 1407 rank 1 spell 20101 in build 2, rank 5 spell 20105 in
	// build 1, maxRank 5 on both (04-verify-fixtures.sql, 5).
	assert.Equal(t, TalentDTO{TalentID: 1407, SpellID: 20101, Rank: 1, MaxRank: 5}, learned[20101])
	assert.Equal(t, TalentDTO{TalentID: 1407, SpellID: 20105, Rank: 5, MaxRank: 5}, learned[20105])
}

// The tree points must stand in tab order and the talents in the tree grid order -
// the query orders by (tab, row, col) and the service must not shuffle it.
func TestIntegrationTalentsKelesOrder(t *testing.T) {
	svc := integrationService(t)

	data, found, err := svc.GetByID(t.Context(), 2507)
	require.NoError(t, err)
	require.True(t, found)
	for _, spec := range data.Specs {
		for i := 1; i < len(spec.Trees); i++ {
			assert.Lessf(t, spec.Trees[i-1].Tab, spec.Trees[i].Tab, "trees ordered by tab")
		}
		for _, tree := range spec.Trees {
			assert.NotZerof(t, tree.Points, "tree %d of spec %d has points", tree.Tab, spec.Spec)
			assert.NotEmptyf(t, tree.Talents, "tree %d of spec %d has talents", tree.Tab, spec.Spec)
			for _, talent := range tree.Talents {
				assert.GreaterOrEqualf(t, talent.MaxRank, talent.Rank, "rank %d of talent %d within maxRank %d",
					talent.Rank, talent.TalentID, talent.MaxRank)
				assert.Greaterf(t, talent.SpellID, uint32(0), "learned spell present")
			}
		}
	}
}

// TestIntegrationTalentsMatchCard is the contract between the two endpoints that
// read the same rows: the points per build and per tree of the talents endpoint
// must equal the talents block of the card, for the dual-build character and for
// the single-build one (28/13 for 2507, 71 for 346).
func TestIntegrationTalentsMatchCard(t *testing.T) {
	pool := integrationDB(t)
	talentsSvc := NewService(NewSQLCRepository(gendb.New(pool)))
	cardSvc := characters.NewService(characters.NewSQLCRepository(gendbcharacters.New(pool)))

	for _, id := range []int32{2507, 346, 328} {
		detail, found, err := cardSvc.GetByID(t.Context(), id)
		require.NoErrorf(t, err, "card for %d", id)
		require.Truef(t, found, "card for %d", id)
		data, found, err := talentsSvc.GetByID(t.Context(), id)
		require.NoErrorf(t, err, "talents for %d", id)
		require.Truef(t, found, "talents for %d", id)

		assert.Equalf(t, detail.HasSecondBuild, data.HasSecondBuild, "same group columns for %d", id)
		if detail.ActiveSpec != nil {
			require.NotNilf(t, data.ActiveSpec, "activeSpec of %d", id)
			assert.Equalf(t, *detail.ActiveSpec, *data.ActiveSpec, "activeSpec of %d", id)
		} else {
			assert.Nilf(t, data.ActiveSpec, "activeSpec of %d", id)
		}

		if detail.Talents == nil {
			assert.Emptyf(t, data.Specs, "the card has no talents block, the list is empty for %d", id)
			continue
		}
		require.Lenf(t, data.Specs, len(detail.Talents.Specs), "same build count for %d", id)
		for i, cardSpec := range detail.Talents.Specs {
			assert.Equalf(t, int(cardSpec.Points), data.Specs[i].Points, "build %d points of %d", cardSpec.Spec, id)
			require.Lenf(t, data.Specs[i].Trees, len(cardSpec.Trees), "build %d tree count of %d", cardSpec.Spec, id)
			for j, cardTree := range cardSpec.Trees {
				assert.Equalf(t, cardTree.Tab, data.Specs[i].Trees[j].Tab, "build %d tree %d of %d", cardSpec.Spec, j, id)
				assert.Equalf(t, int(cardTree.Points), data.Specs[i].Trees[j].Points,
					"build %d tree %d points of %d", cardSpec.Spec, cardTree.Tab, id)
			}
		}
	}
}

// 506 Amaneia exists and has no talent rows: the answer is the character with an
// empty specs list, and the by-name route reaches it too.
func TestIntegrationTalentsEmptyAndByName(t *testing.T) {
	svc := integrationService(t)

	data, found, err := svc.GetByID(t.Context(), 506)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "Amaneia", data.CharacterName)
	assert.NotNil(t, data.Specs)
	assert.Empty(t, data.Specs)
	assert.False(t, data.HasSecondBuild)

	byName, found, err := svc.GetByName(t.Context(), "keles")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, int32(2507), byName.CharacterID)
	assert.Equal(t, "Keles", byName.CharacterName, "the answer keeps the server's spelling")
	require.Len(t, byName.Specs, 2)
}

func TestIntegrationTalentsNotFound(t *testing.T) {
	svc := integrationService(t)

	_, found, err := svc.GetByID(t.Context(), 999999)
	require.NoError(t, err)
	assert.False(t, found, "a missing character is a miss, not an error")

	_, found, err = svc.GetByName(t.Context(), "Nobody")
	require.NoError(t, err)
	assert.False(t, found)
}

// handlerIntegrationRouter mounts the feature over the real database the way app.go does.
func handlerIntegrationRouter(t *testing.T) *gin.Engine {
	t.Helper()

	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	NewHandler(integrationService(t), "enUS", testLogger()).Register(r)
	return r
}

// The whole HTTP contract over the fixtures: envelope, locale echo in meta (the
// locale selects nothing), the specs shape in the JSON, and the 404 problem body.
func TestIntegrationTalentsRoutes(t *testing.T) {
	r := handlerIntegrationRouter(t)

	w := getRoute(r, "/api/v1/characters/2507/talents?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	body := decodeBody(t, w)

	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Locale: "ruRU"}, meta)

	var data Response
	require.NoError(t, json.Unmarshal(body["data"], &data))
	assert.Equal(t, int32(2507), data.CharacterID)
	require.Len(t, data.Specs, 2)
	assert.Equal(t, 28, data.Specs[0].Points)

	// The empty case answers the empty array through HTTP too, and no ?locale=
	// means the configured default.
	w = getRoute(r, "/api/v1/characters/by-name/Amaneia/talents")
	require.Equal(t, http.StatusOK, w.Code)
	body = decodeBody(t, w)
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, "enUS", meta.Locale)
	var empty map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body["data"], &empty))
	require.Contains(t, empty, "specs")
	assert.JSONEq(t, "[]", string(empty["specs"]), "the character without talents answers an empty array")

	w = getRoute(r, "/api/v1/characters/999999/talents")
	require.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, "Character with id 999999 not found", problem.Detail)
}
