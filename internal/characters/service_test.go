package characters

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altwazar/acore-api/internal/catalog"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// fakeRepository records the last call and answers with canned data; the service
// tests check both the answer shape and what reached the data layer. The card fields
// are canned answers of the seven card queries; a zero CardBase with cardOK=false is
// the "no such character" case.
type fakeRepository struct {
	total  int64
	rows   []Row
	err    error
	calls  int
	lastF  Filters
	lastBy []any // field, order, limit, offset of the last List

	card       CardBase
	cardOK     bool
	teams      []ArenaTeamRow
	brackets   []ArenaBracketRow
	ach        AchievementsRow
	skillRows  []SkillRow
	talentRows []TalentPointRow
	lastID     int32  // guid of the last card call
	lastName   string // name of the last card call
}

func (f *fakeRepository) Count(ctx context.Context, fl Filters) (int64, error) {
	f.calls++
	f.lastF = fl
	return f.total, f.err
}

func (f *fakeRepository) List(ctx context.Context, fl Filters, field, order string, limit, offset int) ([]Row, error) {
	f.calls++
	f.lastF = fl
	f.lastBy = []any{field, order, limit, offset}
	return f.rows, f.err
}

func (f *fakeRepository) CardBaseByID(ctx context.Context, id int32) (CardBase, bool, error) {
	f.calls++
	f.lastID = id
	return f.card, f.cardOK, f.err
}

func (f *fakeRepository) CardBaseByName(ctx context.Context, name string) (CardBase, bool, error) {
	f.calls++
	f.lastName = name
	return f.card, f.cardOK, f.err
}

func (f *fakeRepository) ArenaTeams(ctx context.Context, id int32) ([]ArenaTeamRow, error) {
	f.lastID = id
	return f.teams, f.err
}

func (f *fakeRepository) ArenaBrackets(ctx context.Context, id int32) ([]ArenaBracketRow, error) {
	f.lastID = id
	return f.brackets, f.err
}

func (f *fakeRepository) Achievements(ctx context.Context, id int32) (AchievementsRow, error) {
	f.lastID = id
	return f.ach, f.err
}

func (f *fakeRepository) Skills(ctx context.Context, id int32) ([]SkillRow, error) {
	f.lastID = id
	return f.skillRows, f.err
}

func (f *fakeRepository) TalentPoints(ctx context.Context, id int32) ([]TalentPointRow, error) {
	f.lastID = id
	return f.talentRows, f.err
}

func TestParseQueryDefaults(t *testing.T) {
	q, err := ParseQuery(url.Values{}, "enUS")
	require.NoError(t, err)
	assert.Equal(t, 1, q.Page)
	assert.Equal(t, 50, q.PerPage, "the product default of the page size")
	assert.Equal(t, "id", q.Sort)
	assert.Equal(t, "asc", q.Order)
	assert.Equal(t, "enUS", q.Locale)
	assert.Nil(t, q.Race)
	assert.Nil(t, q.Class)
	assert.Nil(t, q.Gender)
	assert.Nil(t, q.Faction, "no faction parameter means both factions")
	assert.Nil(t, q.GuildID)
	assert.Nil(t, q.GuildName, "no guild parameter means no guild search")
	assert.Nil(t, q.Name, "no name parameter means no search")
	assert.Nil(t, q.IsBot, "no isBot parameter means all")
}

func TestParseQueryAcceptsFilters(t *testing.T) {
	q, err := url.ParseQuery("race=4&class=11&gender=0&faction=Horde&guildId=21&guildName=Restless+Fools&name=+KeLeS+&isBot=true&page=2&perPage=10&sort=guildName&order=desc&locale=ruRU")
	require.NoError(t, err)

	parsed, err := ParseQuery(q, "enUS")
	require.NoError(t, err)
	require.NotNil(t, parsed.Race)
	assert.Equal(t, uint8(4), *parsed.Race)
	require.NotNil(t, parsed.Class)
	assert.Equal(t, uint8(11), *parsed.Class)
	require.NotNil(t, parsed.Gender)
	assert.Equal(t, uint8(0), *parsed.Gender)
	require.NotNil(t, parsed.Faction)
	assert.Equal(t, catalog.FactionHorde, *parsed.Faction, "the faction is the catalog value, spelled as the response spells it")
	require.NotNil(t, parsed.GuildID)
	assert.Equal(t, int32(21), *parsed.GuildID)
	require.NotNil(t, parsed.GuildName)
	assert.Equal(t, "Restless Fools", *parsed.GuildName, "the guild term keeps its case as well")
	require.NotNil(t, parsed.Name)
	assert.Equal(t, "KeLeS", *parsed.Name, "the term is trimmed but keeps its case")
	require.NotNil(t, parsed.IsBot)
	assert.True(t, *parsed.IsBot)
	assert.Equal(t, 2, parsed.Page)
	assert.Equal(t, 10, parsed.PerPage)
	assert.Equal(t, "guildName", parsed.Sort)
	assert.Equal(t, "desc", parsed.Order)
	assert.Equal(t, "ruRU", parsed.Locale)
}

// In-range but unknown ids (race 9 is the NPC Goblin, class 10 is unused) parse
// fine: the selection is empty, the request is not.
func TestParseQueryValidButEmptyIdsParse(t *testing.T) {
	// A character name longer than varchar(12) and a guild term longer than varchar(24)
	// are terms nothing can match: they parse and the selection comes back empty,
	// exactly like an unused id does.
	for _, query := range []string{"race=9", "race=21", "class=10", "guildId=999", "name=aaaaaaaaaaaaa", "guildName=aaaaaaaaaaaaaaaaaaaaaaaaa"} {
		q, err := url.ParseQuery(query)
		require.NoError(t, err)
		_, err = ParseQuery(q, "enUS")
		require.NoErrorf(t, err, "query %q must parse", query)
	}
}

func TestParseQueryRejectsBadParameters(t *testing.T) {
	cases := []struct{ query, wantFragment string }{
		{"race=0", "race"},
		{"race=22", "race"},
		{"race=abc", "race"},
		{"class=12", "class"},
		{"gender=2", "gender"},
		{"guildId=0", "guildId"},
		{"guildId=-5", "guildId"},
		{"guildName=%20", "guildName"},
		{"name=%20", "name"},
		{"isBot=yes", "isBot"},
		{"sort=faction", "sort"},
		{"sort=guildId", "sort"},
		{"order=DESC", "order"},
		{"locale=xxYY", "locale"},
		{"perPage=101", "perPage"},
	}
	for _, tc := range cases {
		q, err := url.ParseQuery(tc.query)
		require.NoError(t, err)
		_, err = ParseQuery(q, "enUS")
		require.Errorf(t, err, "query %q must be rejected", tc.query)
		assert.Contains(t, err.Error(), tc.wantFragment)
	}
}

// The LIKE wildcards are characters of the term, never operators: ?name=% and ?guildName=_
// arrive at the service untouched, and the repository escapes them where the LIKE is
// built. A term made only of wildcards is therefore a valid search that finds nothing,
// not a bad request. Both search filters are checked because they share one parser shape
// and one pattern builder.
func TestParseQuerySearchWildcardsAreOrdinaryCharacters(t *testing.T) {
	for _, term := range []string{"%", "_", `\`, "%_%", `a\%b`} {
		for _, param := range []string{"name", "guildName"} {
			values := url.Values{}
			values.Set(param, term)
			parsed, err := ParseQuery(values, "enUS")
			require.NoErrorf(t, err, "term %q of %s must parse", term, param)
			switch param {
			case "name":
				require.NotNil(t, parsed.Name)
				assert.Equalf(t, term, *parsed.Name, "term %q must survive the parser as is", term)
			case "guildName":
				require.NotNil(t, parsed.GuildName)
				assert.Equalf(t, term, *parsed.GuildName, "term %q must survive the parser as is", term)
			}
		}
	}
}

// isBot=all is the explicit form of "no filtering".
func TestParseQueryIsBotAll(t *testing.T) {
	q, err := url.ParseQuery("isBot=all")
	require.NoError(t, err)
	parsed, err := ParseQuery(q, "enUS")
	require.NoError(t, err)
	assert.Nil(t, parsed.IsBot)
}

// Both factions parse, and "all" is the explicit form of "no filtering" - the same tri-state
// shape as isBot. The faction names are spelled exactly as the faction field of the response
// spells them, so a client sends back what it read.
func TestParseQueryFactionValues(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  *catalog.Faction
	}{
		{"all", nil},
		{"", nil},
		{"Alliance", factionPtr(catalog.FactionAlliance)},
		{"Horde", factionPtr(catalog.FactionHorde)},
	} {
		parsed, err := ParseQuery(mustQuery("faction="+tc.value), "enUS")
		require.NoErrorf(t, err, "faction=%q must parse", tc.value)
		if tc.want == nil {
			assert.Nilf(t, parsed.Faction, "faction=%q means no filtering", tc.value)
			continue
		}
		require.NotNilf(t, parsed.Faction, "faction=%q", tc.value)
		assert.Equalf(t, *tc.want, *parsed.Faction, "faction=%q", tc.value)
	}
}

// The faction name is not folded: a filter that quietly accepted "alliance" would have to
// accept every other spelling too, and the contract has exactly three values.
func TestParseQueryRejectsFactionSpellings(t *testing.T) {
	for _, value := range []string{"alliance", "HORDE", "Neutral", "Альянс", "1", "0"} {
		parsed, err := ParseQuery(mustQuery("faction="+url.QueryEscape(value)), "enUS")
		require.Errorf(t, err, "faction=%q must be rejected", value)
		assert.Nil(t, parsed.Faction)
		assert.Contains(t, err.Error(), "faction")
	}
}

// faction is a race set, so it composes with the race filter and can ask a combination
// nothing can answer: the NightElf is Alliance, and Horde + race=4 is a valid empty
// selection, not an error - the same rule as race=9.
func TestParseQueryFactionCombinesWithRace(t *testing.T) {
	parsed, err := ParseQuery(mustQuery("faction=Horde&race=4"), "enUS")
	require.NoError(t, err)
	require.NotNil(t, parsed.Faction)
	assert.Equal(t, catalog.FactionHorde, *parsed.Faction)
	require.NotNil(t, parsed.Race)
	assert.Equal(t, uint8(4), *parsed.Race)
}

func TestServiceListAssemblesCards(t *testing.T) {
	repo := &fakeRepository{
		total: 51,
		rows: []Row{
			{ID: 2507, Name: "Keles", Level: 31, Gender: 1, Race: 4, Class: 11, GuildID: 21, GuildName: "Restless Fools", HasGuild: true, IsBot: false},
			{ID: 2501, Name: "Newbie", Level: 1, Gender: 0, Race: 9, Class: 1, HasGuild: false, IsBot: true},
		},
	}
	svc := NewService(repo)

	q, err := ParseQuery(mustQuery("page=3&perPage=5&sort=level&order=desc"), "enUS")
	require.NoError(t, err)

	cards, meta, err := svc.List(context.Background(), q)
	require.NoError(t, err)

	assert.Equal(t, httpx.ListMeta{Page: 3, PerPage: 5, Total: 51, Locale: "enUS", Sort: "level", Order: "desc"}, meta)

	require.Len(t, cards, 2)
	assert.Equal(t, int32(2507), cards[0].ID)
	assert.Equal(t, "Keles", cards[0].Name)
	assert.Equal(t, 4, cards[0].Race)
	require.NotNil(t, cards[0].RaceName)
	assert.Equal(t, "NightElf", *cards[0].RaceName)
	require.NotNil(t, cards[0].Faction)
	assert.Equal(t, "Alliance", *cards[0].Faction)
	require.NotNil(t, cards[0].ClassName)
	assert.Equal(t, "Druid", *cards[0].ClassName)
	require.NotNil(t, cards[0].GenderName)
	assert.Equal(t, "Female", *cards[0].GenderName)
	require.NotNil(t, cards[0].Guild)
	assert.Equal(t, GuildRef{ID: 21, Name: "Restless Fools"}, *cards[0].Guild)
	assert.False(t, cards[0].IsBot)

	// The guild-less row carries no guild block at all (AGENTS.md: absent, not null).
	assert.Nil(t, cards[1].Guild)
	assert.True(t, cards[1].IsBot)
	// A code outside the dictionary keeps its number and loses only the name.
	assert.Equal(t, 9, cards[1].Race)
	assert.Nil(t, cards[1].RaceName)
	assert.Nil(t, cards[1].Faction)
}

func TestServiceListEmptySelection(t *testing.T) {
	repo := &fakeRepository{total: 0}
	svc := NewService(repo)

	cards, meta, err := svc.List(context.Background(), Query{Page: 1, PerPage: 50, Sort: "id", Order: "asc", Locale: "enUS"})
	require.NoError(t, err)
	assert.Zero(t, meta.Total)
	require.NotNil(t, cards)
	assert.Empty(t, cards, "the empty selection still answers an array")
	assert.Equal(t, 1, repo.calls, "no page query when the count is zero")
}

func TestServiceListPassesFiltersAndPage(t *testing.T) {
	repo := &fakeRepository{total: 7}
	svc := NewService(repo)

	q, err := ParseQuery(mustQuery("race=4&faction=Alliance&guildId=21&guildName=dyn&name=ke&isBot=false&page=2&perPage=3&sort=name"), "enUS")
	require.NoError(t, err)

	_, _, err = svc.List(context.Background(), q)
	require.NoError(t, err)

	require.NotNil(t, repo.lastF.Race)
	assert.Equal(t, uint8(4), *repo.lastF.Race)
	require.NotNil(t, repo.lastF.Faction)
	assert.Equal(t, catalog.FactionAlliance, *repo.lastF.Faction, "the repository gets the faction, the race sets are its concern")
	require.NotNil(t, repo.lastF.GuildID)
	assert.Equal(t, int32(21), *repo.lastF.GuildID)
	require.NotNil(t, repo.lastF.GuildName)
	assert.Equal(t, "dyn", *repo.lastF.GuildName, "the repository receives the guild term, not a LIKE pattern")
	require.NotNil(t, repo.lastF.Name)
	assert.Equal(t, "ke", *repo.lastF.Name, "the repository receives the term, not a LIKE pattern")
	require.NotNil(t, repo.lastF.IsBot)
	assert.False(t, *repo.lastF.IsBot)
	assert.Equal(t, []any{"name", "asc", 3, 3}, repo.lastBy, "limit=perPage, offset=(page-1)*perPage")
}

func TestServiceListPropagatesRepositoryError(t *testing.T) {
	repoErr := errors.New("connection reset")
	repo := &fakeRepository{err: repoErr}
	svc := NewService(repo)

	_, _, err := svc.List(context.Background(), Query{Page: 1, PerPage: 50, Sort: "id", Order: "asc", Locale: "enUS"})
	assert.ErrorIs(t, err, repoErr)
}

func mustQuery(raw string) url.Values {
	q, err := url.ParseQuery(raw)
	if err != nil {
		panic(err)
	}
	return q
}

func factionPtr(f catalog.Faction) *catalog.Faction { return &f }
