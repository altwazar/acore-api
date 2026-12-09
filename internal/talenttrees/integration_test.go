package talenttrees

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "acore-api/db/gen/talenttrees"
	"acore-api/internal/catalog"
	"acore-api/internal/platform/httpx"
)

// Integration tests run against the seeded test database (make testdb + make seed);
// without TEST_DB_HOST they skip, exactly like the other features' ones. The expected
// numbers are the fixture coverage written in testdata/seed/README.md and verified by
// discovery/endpoint/api/v1/talents/04-verify-fixtures.sql: the whole tree reference
// loaded (892 dbc_talent nodes, 33 dbc_talenttab trees, 2310 rank spells, 675 icons),
// so the catalog answers the full 30 class trees over 829 class nodes.

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		t.Skip("TEST_DB_HOST не задан — интеграционные тесты требуют make testdb и make seed")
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

// The unfiltered catalog is the whole reference: 30 trees, 829 nodes (892 minus the
// 63 of the three pet trees), every tree named, classed and imaged, nodes in grid
// order, ranks a gapless run.
func TestIntegrationCatalogComplete(t *testing.T) {
	svc := integrationService(t)

	trees, err := svc.List(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, trees, 30, "ten classes x three trees, the pet trees excluded")

	nodeCount := 0
	seenNodes := map[int32]bool{}
	for _, tree := range trees {
		assert.NotEmptyf(t, tree.Name, "tree %d must carry its name", tree.TreeID)
		assert.NotEmptyf(t, tree.Icon, "tree %d must carry its icon", tree.TreeID)
		assert.NotEmptyf(t, tree.ClassName, "class %d must resolve in the dictionary", tree.Class)
		assert.NotEmptyf(t, tree.Image, "tree %d must carry an art stem", tree.TreeID)
		assert.Equalf(t, fmt.Sprintf("%s_%d", strings.ToLower(tree.ClassName), tree.Tab+1), tree.Image,
			"the art stem is the lowercased class and the one-based tab")

		var prevRow, prevCol int = -1, -1
		for _, node := range tree.Talents {
			nodeCount++
			assert.Falsef(t, seenNodes[node.ID], "talent %d answered twice", node.ID)
			seenNodes[node.ID] = true
			assert.NotEmptyf(t, node.Name, "talent %d must carry a name", node.ID)
			assert.NotEmptyf(t, node.Icon, "talent %d must carry an icon", node.ID)
			if prevRow >= 0 {
				assert.Truef(t, node.Row > prevRow || (node.Row == prevRow && node.Col > prevCol),
					"tree %d answers its nodes in grid order", tree.TreeID)
			}
			prevRow, prevCol = node.Row, node.Col

			assert.Equalf(t, len(node.Ranks), node.MaxRank, "talent %d: maxRank equals the ranks run", node.ID)
			for i, rank := range node.Ranks {
				assert.Equalf(t, i+1, rank.Rank, "talent %d rank numbers are a run from 1", node.ID)
				assert.Greaterf(t, rank.SpellID, int32(0), "talent %d rank %d has a spell", node.ID, i+1)
				assert.NotEmptyf(t, rank.Description, "talent %d rank %d has a description", node.ID, i+1)
			}
		}
	}
	assert.Equal(t, 829, nodeCount, "892 dbc_talent rows minus the 63 pet nodes")
	assert.Len(t, seenNodes, 829)
}

// TestIntegrationCatalogMatchesDictionary is the stage 9 cross-check: the 30 class
// tree rows of dbc_talenttab agree with the Go dictionary internal/catalog built
// from the same table - names and the art stems derived from the class dictionary.
func TestIntegrationCatalogMatchesDictionary(t *testing.T) {
	svc := integrationService(t)

	trees, err := svc.List(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, trees, 30)
	for _, tree := range trees {
		class, tab := uint8(tree.Class), uint8(tree.Tab)
		name, ok := catalog.TalentTreeName(class, tab)
		require.Truef(t, ok, "the dictionary must know class %d tab %d", class, tab)
		assert.Equalf(t, name, tree.Name, "database tree name and Go dictionary agree for class %d tab %d", class, tab)

		image, ok := catalog.TalentTreeImage(class, tab)
		require.Truef(t, ok, "the class dictionary must know class %d", class)
		assert.Equalf(t, image, tree.Image, "art stem agrees for class %d tab %d", class, tab)
	}
}

// The paladin fixture of the discovery file (04-verify-fixtures.sql, 7): trees 382
// Holy / 383 Protection / 381 Retribution in tab order, 26 nodes each, the Holy
// tree's icon is the tab icon of the database, not a guess.
func TestIntegrationCatalogPaladin(t *testing.T) {
	svc := integrationService(t)
	class := uint8(2)

	trees, err := svc.List(t.Context(), &class)
	require.NoError(t, err)
	require.Len(t, trees, 3)
	assert.Equal(t, []int32{382, 383, 381}, []int32{trees[0].TreeID, trees[1].TreeID, trees[2].TreeID},
		"ordered by tab number, not by tree id")
	assert.Equal(t, []string{"Holy", "Protection", "Retribution"},
		[]string{trees[0].Name, trees[1].Name, trees[2].Name})
	assert.Equal(t, []string{"paladin_1", "paladin_2", "paladin_3"},
		[]string{trees[0].Image, trees[1].Image, trees[2].Image})
	for _, tree := range trees {
		assert.Equal(t, 2, tree.Class)
		assert.Equal(t, "Paladin", tree.ClassName)
		assert.Lenf(t, tree.Talents, 26, "paladin tree %d", tree.TreeID)
	}
	assert.Equal(t, "spell_holy_holybolt", trees[0].Icon, "02-tree-catalog.sql tab icons")

	// Spiritual Focus (1432): row 0 col 1, five ranks, rank 1 spell 20205, no
	// prerequisite. Divine Favor (1433): one rank, its spell 20216 is the one the
	// 2507 fixture learned in both builds, and it names Illumination (1461) at
	// rank 4.
	byID := map[int32]NodeDTO{}
	for _, node := range trees[0].Talents {
		byID[node.ID] = node
	}
	focus := byID[1432]
	assert.Equal(t, "Spiritual Focus", focus.Name)
	assert.Equal(t, 0, focus.Row)
	assert.Equal(t, 1, focus.Col)
	assert.Equal(t, 5, focus.MaxRank)
	assert.Nil(t, focus.Requires)
	assert.Equal(t, int32(20205), focus.Ranks[0].SpellID)

	favor := byID[1433]
	assert.Equal(t, "Divine Favor", favor.Name)
	assert.Equal(t, 1, favor.MaxRank)
	require.Len(t, favor.Requires, 1)
	assert.Equal(t, RequireDTO{TalentID: 1461, Rank: 4}, favor.Requires[0])
	assert.Equal(t, int32(20216), favor.Ranks[0].SpellID)
}

// The two dangling prerequisites travel as-is: the paladin retribution node 1756
// names the unknown talent 1409, the deathknight frost node 1993 names 1994 - both
// at rank 1, both without the target being a node of the answer
// (02-tree-catalog.sql, 3).
func TestIntegrationCatalogDanglingPrereqs(t *testing.T) {
	svc := integrationService(t)

	paladin := uint8(2)
	trees, err := svc.List(t.Context(), &paladin)
	require.NoError(t, err)
	require.Len(t, trees, 3)
	node := findNode(t, trees, 1756)
	require.NotEmpty(t, node.Name)
	require.Len(t, node.Requires, 1)
	assert.Equal(t, RequireDTO{TalentID: 1409, Rank: 1}, node.Requires[0])
	for _, tree := range trees {
		for _, other := range tree.Talents {
			assert.NotEqual(t, int32(1409), other.ID, "the prerequisite target is not in the catalog")
		}
	}

	deathknight := uint8(6)
	trees, err = svc.List(t.Context(), &deathknight)
	require.NoError(t, err)
	node = findNode(t, trees, 1993)
	require.Len(t, node.Requires, 1)
	assert.Equal(t, RequireDTO{TalentID: 1994, Rank: 1}, node.Requires[0])
	for _, tree := range trees {
		for _, other := range tree.Talents {
			assert.NotEqual(t, int32(1994), other.ID, "the prerequisite target is not in the catalog")
		}
	}
}

func findNode(t *testing.T, trees []TreeDTO, id int32) NodeDTO {
	t.Helper()
	for _, tree := range trees {
		for _, node := range tree.Talents {
			if node.ID == id {
				return node
			}
		}
	}
	assert.Failf(t, "node not found", "talent %d absent from the answer", id)
	return NodeDTO{}
}

// The multi-line tooltips survived the fixture round trip (04-verify-fixtures.sql, 8):
// the descriptions arrive with their newlines, template codes unexpanded.
func TestIntegrationCatalogMultilineDescriptions(t *testing.T) {
	svc := integrationService(t)

	trees, err := svc.List(t.Context(), nil)
	require.NoError(t, err)

	multiline, templated := 0, 0
	for _, tree := range trees {
		for _, node := range tree.Talents {
			for _, rank := range node.Ranks {
				if strings.Contains(rank.Description, "\n") {
					multiline++
				}
				if strings.Contains(rank.Description, "$s1") {
					templated++
				}
			}
		}
	}
	assert.Greaterf(t, multiline, 20, "the 21 multi-line descriptions must arrive with their line breaks")
	assert.Greaterf(t, templated, 1000, "the substitution codes are answered unexpanded")
}

// class 10 (the unused WotLK id) answers the empty list; a class outside 1..11 is
// the handler test's 400, never a database question.
func TestIntegrationCatalogUnusedClass(t *testing.T) {
	svc := integrationService(t)
	class := uint8(10)

	trees, err := svc.List(t.Context(), &class)
	require.NoError(t, err)
	assert.NotNil(t, trees)
	assert.Empty(t, trees)
}

// The HTTP contract over the fixtures: envelope, meta total, the filtered answer,
// and that the route answers without authorization concerns (the /catalog prefix is
// public - the auth middleware is covered by internal/auth, here the point is that
// the route is mounted at the promised path).
func TestIntegrationCatalogRoutes(t *testing.T) {
	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	NewHandler(integrationService(t), "enUS", testLogger()).Register(r)

	w := getRoute(r, "/api/v1/catalog/talent-trees?class=2")
	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data []TreeDTO `json:"data"`
		Meta Meta      `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, Meta{Total: 3, Locale: "enUS"}, body.Meta)
	require.Len(t, body.Data, 3)
	assert.Equal(t, "Holy", body.Data[0].Name)

	// The unfiltered answer keeps 30 trees in meta.total too.
	w = getRoute(r, "/api/v1/catalog/talent-trees")
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, 30, body.Meta.Total)
	require.Len(t, body.Data, 30)

	// An unknown parameter is ignored: the answer stays the unfiltered catalog.
	w = getRoute(r, "/api/v1/catalog/talent-trees?className=paladin")
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, 30, body.Meta.Total)

	w = getRoute(r, "/api/v1/catalog/talent-trees?class=12")
	require.Equal(t, http.StatusBadRequest, w.Code)
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Contains(t, problem.Detail, "class")
}
