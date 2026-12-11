package characters

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altwazar/acore-api/internal/catalog"
)

// likePattern is the whole SQL surface of both search filters, ?name= on
// characters.name and ?guildName= on guild.name: what the queries receive is a finished
// LIKE pattern, so this is where the wildcards of user input must lose
// their power. An unescaped % or _ would turn ?name=% into "match every row", which
// reads like a broken search box rather than an empty result.
func TestLikePatternEscapesAndWraps(t *testing.T) {
	cases := []struct {
		term    string
		pattern string // the LIKE pattern the queries must receive
		note    string
	}{
		{"Ke", "%Ke%", "the case is left for LOWER in the query to fold"},
		{"ke le", "%ke le%", "spaces inside the term are ordinary characters"},
		{"%", "%\\%%", "the multi-row wildcard becomes literal"},
		{"_", "%\\_%", "the single-character wildcard becomes literal"},
		{`\`, "%\\\\%", "the escape character escapes itself"},
		{`a%b_c\d`, `%a\%b\_c\\d%`, "all three at once"},
		{"Тест", "%Тест%", "a multi-byte term is copied rune by rune"},
	}
	for _, tc := range cases {
		term := tc.term
		got := likePattern(&term)
		require.NotNil(t, got)
		assert.Equalf(t, tc.pattern, *got, "term %q", tc.term)
	}
}

// A nil filter field is "not filtering": the generated query checks narg IS NULL, so
// the parameter has to arrive NULL rather than as a pattern that matches everything.
func TestLikePatternNilStaysNil(t *testing.T) {
	assert.Nil(t, likePattern(nil))
	assert.False(t, nullString(likePattern(nil)).Valid, "NULL reaches the driver")
}

// filterArgs is where the two search terms become the two LIKE patterns of the WHERE
// clause: Name fills NameLike (characters.name) and GuildName fills GuildNameLike
// (guild.name). A term that is not set has to arrive NULL, not as "%" that matches
// everything, because the generated queries guard on "narg IS NULL".
func TestFilterArgsBuildsBothSearchPatterns(t *testing.T) {
	guildName, name := "Dyn", "Ke"
	set := filterArgs(Filters{GuildName: &guildName, Name: &name})
	require.True(t, set.GuildNameLike.Valid)
	assert.Equal(t, "%Dyn%", set.GuildNameLike.String, "the guild term is escaped and wrapped like the name term")
	require.True(t, set.NameLike.Valid)
	assert.Equal(t, "%Ke%", set.NameLike.String)

	bare := filterArgs(Filters{})
	assert.False(t, bare.GuildNameLike.Valid, "no guild term means a NULL parameter")
	assert.False(t, bare.NameLike.Valid, "no name term means a NULL parameter")
}

// nullFaction is the whole SQL surface of ?faction=: the queries read a flag, '1' for Alliance
// and '0' for Horde, and pick the race set of that faction. An unset filter must arrive NULL so
// the "narg IS NULL" guard disables the predicate; a value that is neither of the two must arrive
// as something that matches no row rather than as NULL, which would switch the filter off.
func TestNullFactionMapsToFactionFlags(t *testing.T) {
	alliance, horde := catalog.FactionAlliance, catalog.FactionHorde

	allianceArg := nullFaction(&alliance)
	require.True(t, allianceArg.Valid)
	assert.Equal(t, "1", allianceArg.String)

	hordeArg := nullFaction(&horde)
	require.True(t, hordeArg.Valid)
	assert.Equal(t, "0", hordeArg.String)

	assert.False(t, nullFaction(nil).Valid, "no faction means a NULL parameter")

	unknown := catalog.Faction("Yu'lon")
	escaped := nullFaction(&unknown)
	require.True(t, escaped.Valid, "an unknown faction is not the same as no filter")
	assert.NotContains(t, []string{"1", "0"}, escaped.String, "an unknown faction matches no race set")
}

// The race sets of the faction filter live twice: as the dictionary in internal/catalog, which
// names the faction of a race in the response, and as the two IN lists in the SQL of every list
// query, which does the filtering. Nothing at compile time ties them together, so this test reads
// the query file and fails when one of the two drifts - a silently different set would answer a
// list whose own faction field contradicts the filter that produced it.
func TestFactionRaceSetsMatchTheCatalog(t *testing.T) {
	queries, err := os.ReadFile(filepath.Join("..", "..", "db", "queries", "characters", "characters.sql"))
	require.NoError(t, err, "the guard reads the queries it protects")
	sql := string(queries)

	// Every query of the file carries the predicate: the count and one per sortable field
	// and direction, each reading the placeholder three times (the IS NULL guard and the two
	// branches of the CASE).
	names := regexp.MustCompile(`(?m)^-- name: `).FindAllString(sql, -1)
	require.NotEmpty(t, names, "the queries file must hold the list queries")
	for _, branch := range []string{
		"sqlc.narg(faction) IS NULL",
		"CASE WHEN sqlc.narg(faction) = '1' THEN c.race IN",
		"WHEN sqlc.narg(faction) = '0' THEN c.race IN",
	} {
		assert.Equalf(t, len(names), strings.Count(sql, branch),
			"the faction predicate must be in each of the %d queries: %q", len(names), branch)
	}

	// Both IN lists of the SQL are read back as sets of race ids.
	sets := map[string][]uint8{}
	for _, match := range regexp.MustCompile(`c\.race IN \(([^)]*)\)`).FindAllStringSubmatch(sql, -1) {
		var ids []uint8
		for _, raw := range strings.Split(match[1], ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 8)
			require.NoErrorf(t, err, "the race %q in the SQL must be a number", raw)
			ids = append(ids, uint8(id))
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		sets[strings.Join(strings.Fields(fmt.Sprint(ids)), ",")] = ids
	}
	require.Len(t, sets, 2, "the queries must hold exactly two race sets: Alliance and Horde")

	for _, faction := range []catalog.Faction{catalog.FactionAlliance, catalog.FactionHorde} {
		want := catalog.RacesByFaction(faction)
		key := strings.Join(strings.Fields(fmt.Sprint(want)), ",")
		require.Containsf(t, sets, key,
			"the race set %s from internal/catalog (%v) is missing from the faction SQL predicate", faction, want)
	}
	assert.NotContains(t, sets, strings.Join(strings.Fields(fmt.Sprint(append(
		catalog.RacesByFaction(catalog.FactionAlliance), catalog.RacesByFaction(catalog.FactionHorde)...))), ","),
		"the two sets must not merge into one: that would make faction unable to tell the factions apart")
}
