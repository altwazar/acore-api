package talenttrees

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "github.com/altwazar/acore-api/db/gen/talenttrees"
	"github.com/altwazar/acore-api/internal/catalog"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Integration tests run against the seeded test database (make testdb + make seed);
// without TEST_DB_HOST they skip, exactly like the other features' ones. The expected
// numbers are the fixture coverage written in testdata/seed/README.md and verified by
// discovery/endpoint/api/v1/talents/04-verify-fixtures.sql: the whole tree reference
// loaded (892 dbc_talent nodes, 33 dbc_talenttab trees, 2695 rank and closure spells,
// 675 icons, 29 durations, 12 radii), so the catalog answers the full 30 class trees
// over 829 class nodes.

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

// The unfiltered catalog is the whole reference: 30 trees, 829 nodes (892 minus the
// 63 of the three pet trees), every tree named, classed and imaged, nodes in grid
// order, ranks a gapless run.
func TestIntegrationCatalogComplete(t *testing.T) {
	svc := integrationService(t)

	trees, err := svc.List(t.Context(), nil, "enUS")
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

				// spellData closes over the answer: every rank spell has an entry, and
				// so does every $NNNN token its description names (05-spelldata.sql, 5).
				assert.Containsf(t, tree.SpellData, strconv.Itoa(int(rank.SpellID)),
					"tree %d spellData must carry rank spell %d", tree.TreeID, rank.SpellID)
				for _, tok := range spellTokenRe.FindAllString(rank.Description, -1) {
					assert.Containsf(t, tree.SpellData, tok[1:],
						"tree %d spellData must close over the token %s of spell %d", tree.TreeID, tok, rank.SpellID)
				}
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

	trees, err := svc.List(t.Context(), nil, "enUS")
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

// TestIntegrationCatalogLocaleFallback is the aowow-side half of the locale rule:
// the query selects name/description_loc columns by locale, and every loc column
// of dbc_spell/dbc_talenttab is empty on this server, so every locale answers the
// loc0 text - ruRU through the COALESCE/NULLIF fallback, koKR through the service
// mapping it to loc0 (discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql).
func TestIntegrationCatalogLocaleFallback(t *testing.T) {
	svc := integrationService(t)
	class := uint8(2)

	en, err := svc.List(t.Context(), &class, "enUS")
	require.NoError(t, err)
	ru, err := svc.List(t.Context(), &class, "ruRU")
	require.NoError(t, err)
	ko, err := svc.List(t.Context(), &class, "koKR")
	require.NoError(t, err)

	require.Equal(t, en, ru, "empty ruRU loc cells fall back to loc0")
	require.Equal(t, en, ko, "koKR has no aowow column and reads loc0")
}

// The paladin fixture of the discovery file (04-verify-fixtures.sql, 7): trees 382
// Holy / 383 Protection / 381 Retribution in tab order, 26 nodes each, the Holy
// tree's icon is the tab icon of the database, not a guess.
func TestIntegrationCatalogPaladin(t *testing.T) {
	svc := integrationService(t)
	class := uint8(2)

	trees, err := svc.List(t.Context(), &class, "enUS")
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
	trees, err := svc.List(t.Context(), &paladin, "enUS")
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
	trees, err = svc.List(t.Context(), &deathknight, "enUS")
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

	trees, err := svc.List(t.Context(), nil, "enUS")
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

// The spellData probes survive the fixture round trip (05-spelldata.sql, 2-4 and
// 04-verify-fixtures.sql, 10): the stored offsets travel unapplied, durationId and
// radiusId arrive resolved, and the closure lands in the tree that references it -
// never in the others.
func TestIntegrationCatalogSpellDataProbes(t *testing.T) {
	svc := integrationService(t)

	// Priest (class 5, classMask 16): trees in tab order Discipline, Holy, Shadow.
	// Power Infusion (10060) is the tree-granted spell of the Discipline tree,
	// stored 19 and -21 for the "20%" tooltip numbers, its duration row says
	// 15000 ms ($d) and procChance 101 caps "$h" at 100% (05 §2, §3).
	priest := uint8(5)
	trees, err := svc.List(t.Context(), &priest, "enUS")
	require.NoError(t, err)
	require.Len(t, trees, 3)
	pi, ok := trees[0].SpellData["10060"]
	require.True(t, ok, "Power Infusion is a spell of the Discipline tree")
	assert.Equal(t, int32(15000), pi.DurationMs)
	assert.Equal(t, int32(101), pi.ProcChance)
	require.NotEmpty(t, pi.Effects)
	assert.Equal(t, int32(19), pi.Effects[0].BasePoints)
	assert.Equal(t, int32(-21), pi.Effects[1].BasePoints)

	// The Holy tree's Lightwell (724) references $7001, an id no talent ranks -
	// it closes the Holy tree only.
	require.Contains(t, trees[1].SpellData, "7001")
	for _, tree := range []TreeDTO{trees[0], trees[2]} {
		assert.NotContainsf(t, tree.SpellData, "7001",
			"tree %d does not reference $7001 and must not answer it", tree.TreeID)
	}

	// Flamestrike's id 12355 is not a rank spell of the catalog at all - only the
	// mage Fire tree's $12355s1 token brings it into that tree's map (05, 5).
	mage := uint8(8)
	trees, err = svc.List(t.Context(), &mage, "enUS")
	require.NoError(t, err)
	require.Len(t, trees, 3)
	assert.NotContains(t, trees[0].SpellData, "12355")
	assert.Contains(t, trees[1].SpellData, "12355", "the closure reaches the referencing tree")

	// Warrior (class 1): Piercing Howl (12323) is a Fury tree spell ($a1 -> 10 yards,
	// radiusId 13, 05 §4); the DBC radius row has min == max, so no radiusMaxYards.
	warrior := uint8(1)
	trees, err = svc.List(t.Context(), &warrior, "enUS")
	require.NoError(t, err)
	howl, ok := trees[1].SpellData["12323"]
	require.True(t, ok, "Piercing Howl is a spell of the Fury tree")
	require.NotEmpty(t, howl.Effects)
	require.NotNil(t, howl.Effects[0].RadiusYards)
	assert.Equal(t, 10.0, *howl.Effects[0].RadiusYards)
	assert.Nil(t, howl.Effects[0].RadiusMaxYards)

	// The map is never empty and never smaller than the tree's rank-spell set.
	for _, tree := range trees {
		assert.NotEmptyf(t, tree.SpellData, "tree %d carries spellData", tree.TreeID)
	}
}

// class 10 (the unused WotLK id) answers the empty list; a class outside 1..11 is
// the handler test's 400, never a database question.
func TestIntegrationCatalogUnusedClass(t *testing.T) {
	svc := integrationService(t)
	class := uint8(10)

	trees, err := svc.List(t.Context(), &class, "enUS")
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
	assert.NotEmpty(t, body.Data[0].SpellData, "the JSON carries the spellData block")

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
