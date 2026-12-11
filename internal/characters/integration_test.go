package characters

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "github.com/altwazar/acore-api/db/gen/characters"
	"github.com/altwazar/acore-api/internal/catalog"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Integration tests run against the seeded test database (make testdb + make seed);
// without TEST_DB_HOST they skip, exactly like the db package ones. The expected
// numbers are the fixture coverage written in testdata/seed/README.md and verified by
// discovery/endpoint/api/v1/characters/04-verify-fixtures.sql: 58 characters, 51 bots,
// 7 players, 10 guild-less, 48 memberships, guild 21 "Restless Fools" with 7 members of
// which 2 are bots.

func integrationService(t *testing.T) *Service {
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

	return NewService(NewSQLCRepository(gendb.New(pool)))
}

// ask runs one query string through the same parser and service the handler uses.
func ask(t *testing.T, svc *Service, rawQuery string) ([]Card, httpx.ListMeta) {
	t.Helper()

	q, err := url.ParseQuery(rawQuery)
	require.NoError(t, err)
	return askRaw(t, svc, q)
}

// askRaw takes the decoded values directly, which is how a search term built of LIKE
// wildcards is asked for: url.ParseQuery reads a bare % as the start of an escape
// sequence, while the handler receives the value already decoded from the request URL.
func askRaw(t *testing.T, svc *Service, values url.Values) ([]Card, httpx.ListMeta) {
	t.Helper()

	parsed, err := ParseQuery(values, "enUS")
	require.NoErrorf(t, err, "query %v must be valid", values)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cards, meta, err := svc.List(ctx, parsed)
	require.NoErrorf(t, err, "query %v", values)
	return cards, meta
}

func TestIntegrationCharactersListBaseline(t *testing.T) {
	svc := integrationService(t)

	cards, meta := ask(t, svc, "")
	assert.Equal(t, int64(58), meta.Total)
	assert.Equal(t, 1, meta.Page)
	assert.Equal(t, 50, meta.PerPage)
	assert.Equal(t, "id", meta.Sort)
	assert.Equal(t, "asc", meta.Order)
	assert.Equal(t, "enUS", meta.Locale)

	require.Len(t, cards, 50, "the default page holds 50 of the 58 rows")
	for i := 1; i < len(cards); i++ {
		assert.Greater(t, cards[i].ID, cards[i-1].ID, "the default order is id asc")
	}

	bots, players := 0, 0
	for _, card := range cards {
		if card.IsBot {
			bots++
		} else {
			players++
		}
	}
	// The eight rows the page drops are the eight highest guids, and seven of them are
	// the player characters of the seed (2501..2508), so the default page is bots only
	// and the second page carries the players.
	assert.Equal(t, 50, bots)
	assert.Zero(t, players)

	second, meta := ask(t, svc, "page=2")
	require.Len(t, second, 8, "58 rows make the second page the short one")
	assert.Equal(t, int64(58), meta.Total)
	restBots := 0
	for _, card := range second {
		if !card.IsBot {
			players++
		} else {
			restBots++
		}
	}
	assert.Equal(t, 7, players, "the seven player characters sit on the second page")
	assert.Equal(t, 1, restBots, "and the last bot by guid, 1866 Aukpi")
}

func TestIntegrationCharactersPagination(t *testing.T) {
	svc := integrationService(t)

	page1, meta := ask(t, svc, "page=1&perPage=5")
	require.Len(t, page1, 5)
	assert.Equal(t, int64(58), meta.Total)

	page3, meta := ask(t, svc, "page=3&perPage=5")
	require.Len(t, page3, 5)

	// The offset moves the window: no row repeats between page 1 and page 3.
	for _, a := range page1 {
		for _, b := range page3 {
			assert.NotEqual(t, a.ID, b.ID)
		}
	}

	// 58 rows are twelve pages of five: eleven full ones and a tail of three.
	last, meta := ask(t, svc, "page=12&perPage=5")
	require.Len(t, last, 3, "the last page carries the remaining rows")
	assert.Equal(t, int64(58), meta.Total)

	empty, meta := ask(t, svc, "page=13&perPage=5")
	assert.Empty(t, empty)
	assert.Equal(t, int64(58), meta.Total, "a page past the end is empty but the total stands")
}

func TestIntegrationCharactersIsBotFilter(t *testing.T) {
	svc := integrationService(t)

	bots, meta := ask(t, svc, "isBot=true&perPage=100")
	assert.Equal(t, int64(51), meta.Total)
	assert.Len(t, bots, 51)
	for _, card := range bots {
		assert.True(t, card.IsBot)
	}

	players, meta := ask(t, svc, "isBot=false&perPage=100")
	assert.Equal(t, int64(7), meta.Total)
	for _, card := range players {
		assert.False(t, card.IsBot)
	}

	all, meta := ask(t, svc, "isBot=all&perPage=100")
	assert.Equal(t, int64(58), meta.Total)
	assert.Len(t, all, 58)
}

func TestIntegrationCharactersValueFilters(t *testing.T) {
	svc := integrationService(t)

	cases := []struct {
		query string
		total int64
	}{
		{"race=4", 7},   // NightElf
		{"race=9", 0},   // NPC Goblin: valid id, no characters
		{"race=21", 0},  // in range, NPC
		{"class=11", 3}, // Druid
		{"class=10", 0}, // unused id
		{"gender=0", 26},
		{"gender=1", 32},
		{"guildId=999", 0},
		{"guildName=NoSuchGuild", 0}, // a search term that simply does not occur
	}
	for _, tc := range cases {
		_, meta := ask(t, svc, tc.query+"&perPage=100")
		assert.Equalf(t, tc.total, meta.Total, "query %q", tc.query)
	}
}

// The ?faction= fixture numbers, measured on this seed
// (discovery/endpoint/api/v1/characters/12-faction-filter.sql): 22 characters of the 58 are
// Alliance (races 1, 3, 4, 7, 11) and 36 are Horde (2, 5, 6, 8, 10). The two sets partition the
// roster, because the seed carries no NPC race.
func TestIntegrationCharactersFactionFilter(t *testing.T) {
	svc := integrationService(t)

	for _, tc := range []struct {
		query   string
		total   int64
		faction string
	}{
		{"faction=Alliance", 22, "Alliance"},
		{"faction=Horde", 36, "Horde"},
		{"faction=Alliance&isBot=true", 22, "Alliance"},
		{"faction=Alliance&isBot=false", 0, "Alliance"}, // the seven player characters are all Horde
		{"faction=Horde&isBot=false", 7, "Horde"},
		{"faction=Horde&race=4", 0, "Horde"}, // a NightElf cannot be Horde: a valid empty selection
		{"faction=Alliance&race=4", 7, "Alliance"},
		{"faction=Alliance&race=9", 0, "Alliance"}, // an NPC race belongs to neither faction
	} {
		cards, meta := ask(t, svc, tc.query+"&perPage=100")
		assert.Equalf(t, tc.total, meta.Total, "query %q", tc.query)
		assert.Lenf(t, cards, int(tc.total), "query %q: the page matches the total", tc.query)
		for _, card := range cards {
			require.NotNilf(t, card.Faction, "query %q: card %d has no faction field", tc.query, card.ID)
			assert.Equalf(t, tc.faction, *card.Faction,
				"query %q: card %d is race %d, its faction is %s", tc.query, card.ID, card.Race, *card.Faction)
		}
	}

	// The two factions split the roster exactly: nothing is counted twice and nothing is lost.
	alliance, meta := ask(t, svc, "faction=Alliance&perPage=100")
	require.Len(t, alliance, 22)
	assert.Equal(t, int64(22), meta.Total)
	horde, meta := ask(t, svc, "faction=Horde&perPage=100")
	require.Len(t, horde, 36)
	assert.Equal(t, int64(36), meta.Total)
	all, meta := ask(t, svc, "faction=all&perPage=100")
	assert.Equal(t, int64(58), meta.Total, "faction=all is the unfiltered list")
	assert.Equal(t, 58, len(alliance)+len(horde), "the two factions partition the roster")

	seen := make(map[int32]string, 58)
	for _, card := range append(alliance, horde...) {
		require.NotContainsf(t, seen, card.ID, "card %d answers both factions", card.ID)
		seen[card.ID] = *card.Faction
	}
	for _, card := range all {
		if card.Faction == nil {
			continue // a race the catalog does not know carries no faction field
		}
		assert.Equalf(t, *card.Faction, seen[card.ID], "card %d: the filter and the field disagree", card.ID)
	}

	// The faction is a race set, so the SQL sets and the Go dictionary that names the field
	// must agree on every race the seed has.
	for _, card := range all {
		faction, ok := catalog.FactionOf(uint8(card.Race))
		if !ok {
			assert.Nil(t, card.Faction, "race %d is outside the dictionary, so it has no faction field", card.Race)
			continue
		}
		require.NotNil(t, card.Faction)
		assert.Equal(t, string(faction), *card.Faction)
	}
}

// The faction predicate has to sit in all seventeen queries, not only in the count: a list query
// that lost it would answer rows of the other faction under one particular sort. Looping over the
// sort allowlist is what catches that, and the total of every page keeps describing the selection.
func TestIntegrationCharactersFactionFilterUnderEverySort(t *testing.T) {
	svc := integrationService(t)

	for _, field := range sortableFields {
		for _, order := range []string{"asc", "desc"} {
			query := fmt.Sprintf("faction=Horde&sort=%s&order=%s&perPage=100", field, order)
			cards, meta := ask(t, svc, query)
			require.Lenf(t, cards, 36, "query %q", query)
			assert.Equalf(t, int64(36), meta.Total, "query %q", query)
			for _, card := range cards {
				require.NotNilf(t, card.Faction, "query %q: card %d has no faction", query, card.ID)
				assert.Equalf(t, "Horde", *card.Faction, "query %q: card %d is %s", query, card.ID, *card.Faction)
			}
			assertSorted(t, cards, field, order == "desc")
		}
	}
}

// faction composes with the two searches the way the other filters do, and the two factions split
// each searched selection: 17 plus 23 members of a guild name containing "e" are the 40 the guild
// search alone answers, 14 plus 23 characters whose name contains "a" are its 37.
func TestIntegrationCharactersFactionFilterCombines(t *testing.T) {
	svc := integrationService(t)

	cases := []struct {
		query string
		total int64
	}{
		{"guildName=e", 40},
		{"faction=Alliance&guildName=e", 17},
		{"faction=Horde&guildName=e", 23},
		{"name=a", 37},
		{"faction=Alliance&name=a", 14},
		{"faction=Horde&name=a", 23},
		{"guildName=restless", 7},
		{"faction=Horde&guildName=restless", 7},
		{"faction=Alliance&guildName=restless", 0},
		{"faction=Horde&name=ke", 2}, // Kealori and Keles, both Horde
		{"faction=Alliance&name=ke", 0},
	}
	for _, tc := range cases {
		_, meta := ask(t, svc, tc.query+"&perPage=100")
		assert.Equalf(t, tc.total, meta.Total, "query %q", tc.query)
	}
}

// The ?name= fixture numbers, all of them measured on this seed
// (discovery/endpoint/api/v1/characters/05-name-filter.sql).
func TestIntegrationCharactersNameFilter(t *testing.T) {
	svc := integrationService(t)

	cases := []struct {
		term  string
		total int64
	}{
		{"a", 37},
		{"A", 37},
		{"ke", 2},
		{"adnin", 1},
		{"ADNIN", 1},
		{"AdNiN", 1},
		{"del", 1},
		{"zzz", 0},
		{"%", 0},
		{"_", 0},
		{`\`, 0},
		{"%a%", 0},
		{"aaaaaaaaaaaaa", 0}, // varchar(12) holds no name this long, so nothing matches
	}
	for _, tc := range cases {
		cards, meta := askRaw(t, svc, url.Values{"name": []string{tc.term}})
		assert.Equalf(t, tc.total, meta.Total, "term %q", tc.term)
		assert.Lenf(t, cards, int(tc.total), "term %q: the page matches the total", tc.term)
		for _, card := range cards {
			assert.Truef(t, strings.Contains(strings.ToLower(card.Name), strings.ToLower(tc.term)),
				"term %q: %q does not contain it", tc.term, card.Name)
		}
	}
}

// The column is utf8mb4_bin, so a plain LIKE would be case sensitive; the queries wrap
// both sides in LOWER. The three spellings of one name must therefore be the same
// selection - the same row, found by the count and by the page.
func TestIntegrationCharactersNameFilterIgnoresCase(t *testing.T) {
	svc := integrationService(t)

	var first []Card
	for _, term := range []string{"adnin", "ADNIN", "AdNiN", " AdNiN "} {
		cards, meta := askRaw(t, svc, url.Values{"name": []string{term}})
		assert.Equalf(t, int64(1), meta.Total, "term %q", term)
		require.Lenf(t, cards, 1, "term %q", term)
		assert.Equalf(t, int32(47), cards[0].ID, "term %q finds Adnin", term)
		assert.Equalf(t, "Adnin", cards[0].Name, "term %q answers the stored spelling", term)
		if first == nil {
			first = cards
		} else {
			assert.Equal(t, first[0].ID, cards[0].ID)
		}
	}
}

// An unescaped wildcard would match rows the user did not ask for: % is every row, _ is
// any single character, so the seed would answer 58 and 58. The escaping in
// repository.likePattern is what keeps these at zero.
func TestIntegrationCharactersNameFilterEscapesWildcards(t *testing.T) {
	svc := integrationService(t)

	for _, term := range []string{"%", "_", `\`, "%_%", "a%a"} {
		cards, meta := askRaw(t, svc, url.Values{"name": []string{term}})
		assert.Zero(t, meta.Total, "term %q must be searched as literal characters", term)
		assert.Empty(t, cards, "term %q", term)
	}
}

// The search is an ordinary filter: it combines with the others, and meta.total keeps
// describing the same selection as the page under sorting and pagination.
func TestIntegrationCharactersNameFilterCombines(t *testing.T) {
	svc := integrationService(t)

	bots, meta := ask(t, svc, "name=a&isBot=true&perPage=100")
	assert.Equal(t, int64(33), meta.Total)
	players, meta := ask(t, svc, "name=a&isBot=false&perPage=100")
	assert.Equal(t, int64(4), meta.Total)
	assert.Equal(t, int64(37), int64(len(bots)+len(players)), "bots plus players are the unfiltered search")

	_, meta = ask(t, svc, "name=e&race=4&perPage=100")
	assert.Equal(t, int64(4), meta.Total)

	_, meta = askRaw(t, svc, url.Values{"name": []string{"a"}, "guildId": []string{"21"}})
	assert.Equal(t, int64(5), meta.Total)

	// Sorting and paging over a searched selection: utf8mb4_bin byte order, guid as the
	// secondary key, the total standing on every page.
	page1, meta := ask(t, svc, "name=a&sort=name&order=desc&perPage=10")
	assert.Equal(t, int64(37), meta.Total)
	require.Len(t, page1, 10)
	assert.Equal(t, "Zarle", page1[0].Name)
	assert.Equal(t, "Yatarrin", page1[2].Name)

	last, meta := ask(t, svc, "name=a&sort=name&order=desc&page=4&perPage=10")
	assert.Equal(t, int64(37), meta.Total)
	assert.Len(t, last, 7, "the tail of the selection sits on the fourth page")
}

// The ?guildName= fixture numbers, all of them measured on this seed
// (discovery/endpoint/api/v1/characters/06-guild-filter.sql, section 8). One term spans
// several guilds - that is what a substring search is for: "knight" is both
// "Border Knights" and "Knights of Fury", which the whole-name match this parameter used
// to require could not express.
func TestIntegrationCharactersGuildFilter(t *testing.T) {
	svc := integrationService(t)

	cases := []struct {
		term  string
		total int64
	}{
		{"dyn", 4},            // "Dynasty of Winterwood" (2) and "Endless Dynasty" (2)
		{"DYN", 4},            // the column is case insensitive by itself
		{"knight", 4},         // "Border Knights" (2) and "Knights of Fury" (2)
		{"restless fools", 7}, // guild 21, the whole name: the rows the old filter answered
		{"RESTLESS FOOLS", 7},
		{"restless", 7},
		{"e", 40},
		{"of", 17}, // eight guilds carry the word
		{"zzz", 0},
		{"%", 0},
		{"_", 0},
		{`\`, 0},
		{"%o%", 0},
		{"aaaaaaaaaaaaaaaaaaaaaaaaa", 0}, // varchar(24) holds no name this long
	}
	for _, tc := range cases {
		cards, meta := askRaw(t, svc, url.Values{"guildName": []string{tc.term}})
		assert.Equalf(t, tc.total, meta.Total, "term %q", tc.term)
		assert.Lenf(t, cards, int(tc.total), "term %q: the page matches the total", tc.term)
		for _, card := range cards {
			require.NotNilf(t, card.Guild, "term %q: %d has no guild, so it cannot match", tc.term, card.ID)
			assert.Truef(t, strings.Contains(strings.ToLower(card.Guild.Name), strings.ToLower(tc.term)),
				"term %q: guild %q does not contain it", tc.term, card.Guild.Name)
		}
	}
}

// Ten guild-less characters sit in the seed (3, 29, 468, 469, 506, 1737, 1775, 1866,
// 2501, 2503 - the arena captains and the small alts the card fixtures added are among
// them) and no ?guildName= term can reach them: their g.name is NULL, and NULL LIKE
// anything is NULL. The 48 members of this seed are the ceiling of the filter, and a
// broad term like "e" stays below it.
func TestIntegrationCharactersGuildFilterNeverAnswersGuildless(t *testing.T) {
	svc := integrationService(t)

	cards, meta := ask(t, svc, "guildName=e&perPage=100")
	assert.Equal(t, int64(40), meta.Total)
	require.Len(t, cards, 40)
	for _, card := range cards {
		assert.NotNil(t, card.Guild, "guild-less %d must not pass the filter", card.ID)
	}
}

// The one behaviour the guild search takes from its column rather than from the query:
// guild.name is utf8mb4_unicode_ci, so the case of the term cannot change the selection
// and the collation folds diacritics as well. Accented guild names are not in the seed,
// so the folding is measured in discovery only (06-guild-filter.sql, section 2).
func TestIntegrationCharactersGuildFilterIgnoresCase(t *testing.T) {
	svc := integrationService(t)

	var first []Card
	for _, term := range []string{"winterwood", "WINTERWOOD", "WinterWood", " winterwood ", "of winterwood"} {
		cards, meta := askRaw(t, svc, url.Values{"guildName": []string{term}})
		assert.Equalf(t, int64(2), meta.Total, "term %q", term)
		require.Lenf(t, cards, 2, "term %q", term)
		for _, card := range cards {
			assert.Equal(t, "Dynasty of Winterwood", card.Guild.Name, "term %q finds guild 5 only", term)
		}
		if first == nil {
			first = cards
		} else {
			assert.Equal(t, first[0].ID, cards[0].ID, "term %q: the order of the selection is stable", term)
		}
	}
}

// As in the character search, the wildcards of the term are literal characters: an
// unescaped % would answer every member of every guild (_ every member of a one-letter
// name), which reads like a broken search box.
func TestIntegrationCharactersGuildFilterEscapesWildcards(t *testing.T) {
	svc := integrationService(t)

	for _, term := range []string{"%", "_", `\`, "%_%", "a%a"} {
		cards, meta := askRaw(t, svc, url.Values{"guildName": []string{term}})
		assert.Zero(t, meta.Total, "term %q must be searched as literal characters", term)
		assert.Empty(t, cards, "term %q", term)
	}
}

// The guild search is an ordinary filter: it composes with the value filters, with the
// bot rule and with the character search, and it narrows the rows that guildId pins by
// id without contradicting them.
func TestIntegrationCharactersGuildFilterCombines(t *testing.T) {
	svc := integrationService(t)

	bots, meta := ask(t, svc, "guildName=restless&isBot=true&perPage=100")
	assert.Equal(t, int64(2), meta.Total)
	players, meta := ask(t, svc, "guildName=restless&isBot=false&perPage=100")
	assert.Equal(t, int64(5), meta.Total)
	assert.Equal(t, int64(7), int64(len(bots)+len(players)), "bots plus players are the unfiltered search")

	// Guilds 5 and 7 are all bots, so asking for their players is a valid empty search.
	_, meta = ask(t, svc, "guildName=dyn&isBot=false&perPage=100")
	assert.Equal(t, int64(0), meta.Total)
	_, meta = ask(t, svc, "guildName=dyn&isBot=true&perPage=100")
	assert.Equal(t, int64(4), meta.Total)

	_, meta = ask(t, svc, "guildName=e&race=4&perPage=100")
	assert.Equal(t, int64(6), meta.Total)

	// Both LIKE predicates at once: Kealori (1588) and Keles (2507) of guild 21.
	cards, meta := ask(t, svc, "guildName=restless&name=ke&perPage=100")
	assert.Equal(t, int64(2), meta.Total)
	require.Len(t, cards, 2)
	assert.Equal(t, []int32{1588, 2507}, []int32{cards[0].ID, cards[1].ID}, "the default order is id asc")

	// Searched by name and pinned by id: the same guild gives the same rows, an
	// unrelated guild gives none.
	_, meta = ask(t, svc, "guildName=restless&guildId=21&perPage=100")
	assert.Equal(t, int64(7), meta.Total)
	_, meta = ask(t, svc, "guildName=restless&guildId=5&perPage=100")
	assert.Equal(t, int64(0), meta.Total)

	// Sorting and paging over a searched selection: guild names in the
	// utf8mb4_unicode_ci order, c.guid as the tiebreaker, the total standing on every page.
	page1, meta := ask(t, svc, "guildName=of&sort=guildName&order=desc&perPage=10")
	assert.Equal(t, int64(17), meta.Total)
	require.Len(t, page1, 10)
	assert.Equal(t, "Restoration of the Mind", page1[0].Guild.Name)
	assert.Equal(t, int32(369), page1[0].ID, "two members of a guild order by id desc")
	assertSorted(t, page1, "guildName", true)

	page2, meta := ask(t, svc, "guildName=of&sort=guildName&order=desc&page=2&perPage=10")
	assert.Equal(t, int64(17), meta.Total)
	require.Len(t, page2, 7)
	assertSorted(t, page2, "guildName", true)
	for _, card := range append(page1, page2...) {
		assert.Contains(t, strings.ToLower(card.Guild.Name), "of")
	}
}

func TestIntegrationCharactersGuildFilterMixedBots(t *testing.T) {
	svc := integrationService(t)

	byID, meta := ask(t, svc, "guildId=21&perPage=100")
	assert.Equal(t, int64(7), meta.Total)
	require.Len(t, byID, 7)

	byName, meta := ask(t, svc, "guildName=Restless+Fools&perPage=100")
	assert.Equal(t, int64(7), meta.Total)

	// The same selection through both filters.
	for i := range byID {
		assert.Equal(t, byID[i].ID, byName[i].ID)
	}

	bots := 0
	for _, card := range byID {
		require.NotNil(t, card.Guild)
		assert.Equal(t, int32(21), card.Guild.ID)
		assert.Equal(t, "Restless Fools", card.Guild.Name)
		if card.IsBot {
			bots++
		}
	}
	assert.Equal(t, 2, bots, "guild 21 mixes bots and players")

	// Filters combine: bot members of guild 21.
	_, meta = ask(t, svc, "guildId=21&isBot=true&perPage=100")
	assert.Equal(t, int64(2), meta.Total)
}

func TestIntegrationCharactersGuildlessCards(t *testing.T) {
	svc := integrationService(t)

	// Sorting by guildName puts the guild-less rows first in asc order (MySQL NULL
	// order), and their guild block is absent from the JSON (dto.go, handler_test).
	cards, meta := ask(t, svc, "sort=guildName&perPage=100")
	assert.Equal(t, int64(58), meta.Total)
	require.Len(t, cards, 58)

	guildless := 0
	for _, card := range cards[:10] {
		assert.Nil(t, card.Guild)
		guildless++
	}
	assert.Equal(t, 10, guildless, "the ten guild-less characters lead the asc order")
	for _, card := range cards[10:] {
		assert.NotNil(t, card.Guild)
	}
}

func TestIntegrationCharactersSorting(t *testing.T) {
	svc := integrationService(t)

	// The first row of every direction, the boundary ids of the fixture.
	type firstWant struct {
		query string
		id    int32
	}
	wants := []firstWant{
		{"sort=id&order=desc", 2508},
		{"sort=name&order=asc", 47},     // "Adnin", utf8mb4_bin collation
		{"sort=level&order=asc", 2501},  // level 1
		{"sort=level&order=desc", 1775}, // level 80, the highest guid of them
		{"sort=race&order=desc", 437},   // race 11
		{"sort=isBot&order=asc", 2501},  // players first (0), then bots
	}
	for _, w := range wants {
		cards, _ := ask(t, svc, w.query+"&perPage=1")
		require.Lenf(t, cards, 1, "query %q", w.query)
		assert.Equalf(t, w.id, cards[0].ID, "first row of %q", w.query)
	}

	// The order of every sortable field is monotonic on the full page.
	for _, field := range sortableFields {
		for _, order := range []string{"asc", "desc"} {
			cards, _ := ask(t, svc, fmt.Sprintf("sort=%s&order=%s&perPage=100", field, order))
			require.Len(t, cards, 58)
			assertSorted(t, cards, field, order == "desc")
		}
	}
}

// rank maps a card to the value the field orders by. The guild-less rows get the
// NULL rank, which MySQL sorts first in asc and last in desc - treating NULL as the
// global minimum and flipping the comparison for desc reproduces exactly that.
type rank struct {
	isNull bool
	num    int
	text   string
}

func rankOf(card Card, field string) rank {
	switch field {
	case "id":
		return rank{num: int(card.ID)}
	case "name":
		return rank{text: card.Name}
	case "level":
		return rank{num: card.Level}
	case "gender":
		return rank{num: card.Gender}
	case "race":
		return rank{num: card.Race}
	case "class":
		return rank{num: card.Class}
	case "isBot":
		if card.IsBot {
			return rank{num: 1}
		}
		return rank{num: 0}
	case "guildName":
		if card.Guild == nil {
			return rank{isNull: true}
		}
		return rank{text: card.Guild.Name}
	}
	panic("unknown sort field " + field)
}

// lessOrEqual mirrors the SQL ORDER BY: primary value first, c.guid as the secondary
// key in the same direction (db/queries/characters/characters.sql). The names carry
// the utf8mb4_bin collation, so Go's byte-wise string comparison is the same order.
func lessOrEqual(a, b rank, aID, bID int32, field string, desc bool) bool {
	var primary int
	switch {
	case a.isNull != b.isNull:
		primary = 0
		if a.isNull {
			primary = -1
		} else {
			primary = 1
		}
	case field == "name" || field == "guildName":
		primary = compareStrings(a.text, b.text)
	default:
		switch {
		case a.num < b.num:
			primary = -1
		case a.num > b.num:
			primary = 1
		}
	}
	if desc {
		primary = -primary
	}
	switch {
	case primary < 0:
		return true
	case primary > 0:
		return false
	}
	if desc {
		return aID > bID
	}
	return aID < bID
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func assertSorted(t *testing.T, cards []Card, field string, desc bool) {
	t.Helper()

	direction := map[bool]string{true: "desc", false: "asc"}[desc]
	for i := 1; i < len(cards); i++ {
		a, b := rankOf(cards[i-1], field), rankOf(cards[i], field)
		require.Truef(t, lessOrEqual(a, b, cards[i-1].ID, cards[i].ID, field, desc),
			"%s %s: row %d (%d %q) after row %d (%d %q)",
			field, direction, i, cards[i].ID, rankLabel(a), i-1, cards[i-1].ID, rankLabel(b))
	}
}

func rankLabel(r rank) string {
	if r.isNull {
		return "NULL"
	}
	if r.text != "" {
		return r.text
	}
	return fmt.Sprint(r.num)
}

func TestIntegrationCharactersLocaleEcho(t *testing.T) {
	svc := integrationService(t)

	for _, locale := range []string{"enUS", "deDE", "ruRU", "zhCN"} {
		_, meta := ask(t, svc, "locale="+locale)
		assert.Equal(t, locale, meta.Locale)
	}
}
