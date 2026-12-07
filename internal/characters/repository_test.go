package characters

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
