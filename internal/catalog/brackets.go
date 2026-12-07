package catalog

// Arena brackets: the same three-way split written twice in the database -
// character_arena_stats.slot counts 0/1/2 and arena_team.type counts 2/3/5. There is
// no arithmetic between the two numberings (type 5 is slot 2, not slot 3): the
// correspondence is a table, proved by arena_team_member.personalRating equaling
// character_arena_stats.matchMakerRating exactly in the stats row of the bracket the
// team plays in - 84/84, 123/123, 120/120 on the research roster and 23/23 on the
// fixtures (discovery/endpoint/api/v1/characters/08-dictionaries.sql, 1).

// ArenaBracket is the human readable key of a bracket, paired with the code from the
// database in the response (AGENTS.md: code plus key).
type ArenaBracket string

const (
	Bracket2v2 ArenaBracket = "2v2"
	Bracket3v3 ArenaBracket = "3v3"
	Bracket5v5 ArenaBracket = "5v5"
)

// bracketsByTeamType maps arena_team.type; bracketsByStatsSlot maps
// character_arena_stats.slot. Unknown codes on either side have no bracket - the
// response then carries the code alone.
var bracketsByTeamType = map[uint8]ArenaBracket{
	2: Bracket2v2,
	3: Bracket3v3,
	5: Bracket5v5,
}

var bracketsByStatsSlot = map[uint8]ArenaBracket{
	0: Bracket2v2,
	1: Bracket3v3,
	2: Bracket5v5,
}

// BracketForTeamType returns the bracket key of an arena_team.type code.
func BracketForTeamType(teamType uint8) (ArenaBracket, bool) {
	b, ok := bracketsByTeamType[teamType]
	return b, ok
}

// BracketForStatsSlot returns the bracket key of a character_arena_stats.slot code.
func BracketForStatsSlot(slot uint8) (ArenaBracket, bool) {
	b, ok := bracketsByStatsSlot[slot]
	return b, ok
}
