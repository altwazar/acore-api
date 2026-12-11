package characters

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/altwazar/acore-api/internal/catalog"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// defaultPerPage is the page size when the request does not ask for one; it is a
// product decision recorded in the plan, smaller than the MaxPerPage ceiling.
const defaultPerPage = 50

// sortableFields is the ?sort= allowlist: every field of the response that exists in
// the database. faction is deliberately absent - it is derived from race, and sorting
// by it would mean ordering by a CASE expression the discovery stage never measured.
// Filtering by faction is a different matter and does exist: ?faction= is a race set,
// see parseFactionFilter.
// guildName sorts by the guild column with the guild-less characters last (NULL order
// in MySQL: first asc, last desc).
var sortableFields = []string{"id", "name", "level", "gender", "race", "class", "isBot", "guildName"}

// Query is a validated list request: parsed pagination, sorting, locale and the
// filter values, all in their Go types. The handler passes it to the service as is.
type Query struct {
	Race   *uint8
	Class  *uint8
	Gender *uint8
	// Faction is the ?faction= filter: one of the two factions the catalog knows. The
	// characters table has no faction column, so the filter is a race set on the SQL side
	// (repository.nullFaction turns the value into the flag the CASE reads); the response
	// field faction of the same card is derived from race by catalog.FactionOf.
	Faction *catalog.Faction
	GuildID *int32
	// GuildName is the ?guildName= search term: a case-insensitive substring of the guild
	// name, already trimmed. The parameter used to match the whole name, and that is the
	// narrowest case of the search now; guildId remains the way to pin one guild.
	GuildName *string
	// Name is the ?name= search term: a case-insensitive substring of the character
	// name, already trimmed.
	Name  *string
	IsBot *bool

	Page    int
	PerPage int
	Sort    string
	Order   string
	Locale  string
}

func (q Query) filters() Filters {
	return Filters{
		Race:      q.Race,
		Class:     q.Class,
		Gender:    q.Gender,
		Faction:   q.Faction,
		GuildID:   q.GuildID,
		GuildName: q.GuildName,
		Name:      q.Name,
		IsBot:     q.IsBot,
	}
}

// ParseQuery validates the query string. Every rejection produces a human readable
// English detail the handler can put into a 400 problem+json as is. A value that is
// well formed but outside the game's id space (race=99) is a bad request; a value
// that is in range but matches nobody (race=9, guildId=999, a search term longer than
// the column it reads) parses and answers an empty list - the filters are over the data,
// not over a closed enum.
func ParseQuery(q url.Values, defLocale string) (Query, error) {
	pagination, err := httpx.ParsePagination(q, defaultPerPage)
	if err != nil {
		return Query{}, err
	}
	sortField, err := httpx.ParseSortField(q, "id", sortableFields...)
	if err != nil {
		return Query{}, err
	}
	order, err := httpx.ParseOrder(q)
	if err != nil {
		return Query{}, err
	}
	locale, err := httpx.ParseLocale(q, defLocale)
	if err != nil {
		return Query{}, err
	}

	parsed := Query{
		Page:    pagination.Page,
		PerPage: pagination.PerPage,
		Sort:    sortField,
		Order:   order,
		Locale:  locale,
	}
	if parsed.Race, err = parseUint8Filter(q.Get("race"), "race", catalog.MinRaceID, catalog.MaxRaceID); err != nil {
		return Query{}, err
	}
	if parsed.Class, err = parseUint8Filter(q.Get("class"), "class", catalog.MinClassID, catalog.MaxClassID); err != nil {
		return Query{}, err
	}
	if parsed.Gender, err = parseUint8Filter(q.Get("gender"), "gender", catalog.GenderMale, catalog.MaxGenderValue); err != nil {
		return Query{}, err
	}
	if parsed.Faction, err = parseFactionFilter(q.Get("faction")); err != nil {
		return Query{}, err
	}
	if parsed.GuildID, err = parseGuildIDFilter(q.Get("guildId")); err != nil {
		return Query{}, err
	}
	if parsed.GuildName, err = parseGuildNameFilter(q.Get("guildName")); err != nil {
		return Query{}, err
	}
	if parsed.Name, err = parseNameFilter(q.Get("name")); err != nil {
		return Query{}, err
	}
	if parsed.IsBot, err = parseIsBotFilter(q.Get("isBot")); err != nil {
		return Query{}, err
	}
	return parsed, nil
}

// parseUint8Filter reads a small integer filter and checks it against the game id
// range; empty means "not filtering".
func parseUint8Filter(raw string, name string, min, max uint8) (*uint8, error) {
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseUint(raw, 10, 8)
	if err != nil || n < uint64(min) || n > uint64(max) {
		return nil, fmt.Errorf("parameter %s must be a whole number from %d to %d: %q", name, min, max, raw)
	}
	v := uint8(n)
	return &v, nil
}

// parseFactionFilter reads the tri-state all|Alliance|Horde, the same shape as isBot: an
// absent parameter and "all" both mean "no filtering", anything else is one of the two
// factions. The two names are spelled exactly as the faction field of the response spells
// them, so a client can send back what it read; the values are not case folded, because a
// filter that silently accepted a variant would have to keep accepting every other one.
// There is no value for a race no faction claims: the NPC races (9, 12..21) are outside both
// sets, so ?faction= never answers them - they stay reachable through ?race= only.
func parseFactionFilter(raw string) (*catalog.Faction, error) {
	switch raw {
	case "", "all":
		return nil, nil
	case string(catalog.FactionAlliance):
		alliance := catalog.FactionAlliance
		return &alliance, nil
	case string(catalog.FactionHorde):
		horde := catalog.FactionHorde
		return &horde, nil
	default:
		return nil, fmt.Errorf("parameter faction must be all, %s or %s: %q",
			catalog.FactionAlliance, catalog.FactionHorde, raw)
	}
}

func parseGuildIDFilter(raw string) (*int32, error) {
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 {
		return nil, fmt.Errorf("parameter guildId must be a whole number greater than zero: %q", raw)
	}
	v := int32(n)
	return &v, nil
}

// parseGuildNameFilter reads the ?guildName= search term the way the character name term is
// read: trimmed, and empty after trimming is a bad request rather than "match everything".
// The term is not limited to 24 characters: guild.name is varchar(24), so a longer term can
// never match and answers an empty list, the same rule race=9 or guildId=999 follows. The
// LIKE wildcards in the term are kept as literal characters and escaped where the LIKE is
// built (repository.likePattern), so ?guildName=% is a valid term that finds nothing.
//
// The parameter keeps its name and stops being an exact match: a whole name typed here
// answers the same rows the exact filter did, and the search is wider on purpose - the
// discovery measurements list eight guilds for the term "of" - so guildId is the filter that
// pins exactly one guild. The search is also insensitive to diacritics, because guild.name is
// utf8mb4_unicode_ci, unlike the utf8mb4_bin of characters.name
// (discovery/endpoint/api/v1/characters/06-guild-filter.sql).
func parseGuildNameFilter(raw string) (*string, error) {
	if raw == "" {
		return nil, nil
	}
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil, fmt.Errorf("parameter guildName cannot be empty")
	}
	return &name, nil
}

// parseNameFilter reads the ?name= search term the way guildName is read: trimmed, and empty
// after trimming is a bad request rather than "match everything". The term is not limited
// to 12 characters: characters.name is varchar(12), so a longer term can never match and
// answers an empty list, which is the same rule race=9 or guildId=999 follows. The LIKE
// wildcards in the term are kept as literal characters and escaped where the LIKE is built
// (repository.likePattern), so ?name=% is a valid term that finds nothing.
func parseNameFilter(raw string) (*string, error) {
	if raw == "" {
		return nil, nil
	}
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil, fmt.Errorf("parameter name cannot be empty")
	}
	return &name, nil
}

// parseIsBotFilter reads the tri-state all|true|false. An absent parameter and "all"
// both mean "no filtering"; anything else is exactly true or false.
func parseIsBotFilter(raw string) (*bool, error) {
	switch raw {
	case "", "all":
		return nil, nil
	case "true":
		yes := true
		return &yes, nil
	case "false":
		no := false
		return &no, nil
	default:
		return nil, fmt.Errorf(`parameter isBot must be all, true or false: %q`, raw)
	}
}

// Service answers the list request: it asks the repository for the count and the
// page, then turns the numeric codes of the rows into the catalog keys.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// List runs one filtered selection: the count query and the page query see exactly
// the same WHERE, so meta.total always describes the selection the page comes from.
func (s *Service) List(ctx context.Context, q Query) ([]Card, httpx.ListMeta, error) {
	f := q.filters()

	total, err := s.repo.Count(ctx, f)
	if err != nil {
		return nil, httpx.ListMeta{}, err
	}

	meta := httpx.ListMeta{
		Page:    q.Page,
		PerPage: q.PerPage,
		Total:   total,
		Locale:  q.Locale,
		Sort:    q.Sort,
		Order:   q.Order,
	}
	if total == 0 {
		// The empty selection still answers a JSON array, not null.
		return []Card{}, meta, nil
	}

	rows, err := s.repo.List(ctx, f, q.Sort, q.Order, q.PerPage, (q.Page-1)*q.PerPage)
	if err != nil {
		return nil, httpx.ListMeta{}, err
	}

	cards := make([]Card, 0, len(rows))
	for _, row := range rows {
		cards = append(cards, toCard(row))
	}
	return cards, meta, nil
}

// namePtr is the catalog answer as a pointer: a code the dictionary does not know
// loses its name field instead of inventing one (dto.go explains the rule).
func namePtr(name string, ok bool) *string {
	if !ok {
		return nil
	}
	return &name
}

// intPtr, same idea for a code that is only sometimes reported.
func intPtr(v int, ok bool) *int {
	if !ok {
		return nil
	}
	return &v
}

func toCard(row Row) Card {
	card := Card{
		ID:     row.ID,
		Name:   row.Name,
		Level:  row.Level,
		Gender: int(row.Gender),
		Race:   int(row.Race),
		Class:  int(row.Class),
		IsBot:  row.IsBot,
	}
	card.GenderName = namePtr(catalog.GenderName(row.Gender))
	card.RaceName = namePtr(catalog.RaceName(row.Race))
	card.ClassName = namePtr(catalog.ClassName(row.Class))
	if faction, ok := catalog.FactionOf(row.Race); ok {
		f := string(faction)
		card.Faction = &f
	}
	if row.HasGuild {
		card.Guild = &GuildRef{ID: row.GuildID, Name: row.GuildName}
	}
	return card
}

// characterNamePattern is the shape of a character name, the game's own rule: one to
// twelve Latin letters (the name of the fixtures and of the roster follows it). The
// by-name route checks it before the query runs, so an unknown name is a miss that
// answers 404 while a malformed one answers 400 without touching the database.
var characterNamePattern = regexp.MustCompile(`^[A-Za-z]{1,12}$`)

// ParsePathID reads the {id} path parameter. A non-numeric or non-positive id is a bad
// request: unlike a list filter, where an impossible id is a legal empty selection,
// a route to a character that cannot exist is a mistake in the request itself.
func ParsePathID(raw string) (int32, error) {
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("a character id must be a whole number greater than zero: %q", raw)
	}
	return int32(n), nil
}

// ParsePathName reads the {name} path parameter of the by-name route. The case is kept
// as typed: the query folds it on both sides, so Keles, KELES and keles are the same
// character, and the response carries the name as the server spells it.
func ParsePathName(raw string) (string, error) {
	if !characterNamePattern.MatchString(raw) {
		return "", fmt.Errorf("a character name is one to twelve Latin letters: %q", raw)
	}
	return raw, nil
}

// GetByID and GetByName answer one character card, the seven queries of 07-card.sql run
// one after another. ok=false is the case of no such character, which the handler turns
// into 404; a database failure is a real error and answers 500.
//
// The card does not take a locale: every label it prints comes from the Go dictionaries
// in internal/catalog, and those carry one variant because the reference texts have no
// localized column (08-dictionaries.sql).
func (s *Service) GetByID(ctx context.Context, id int32) (*Detail, bool, error) {
	base, ok, err := s.repo.CardBaseByID(ctx, id)
	if err != nil || !ok {
		return nil, ok, err
	}
	return s.build(ctx, base)
}

func (s *Service) GetByName(ctx context.Context, name string) (*Detail, bool, error) {
	base, ok, err := s.repo.CardBaseByName(ctx, name)
	if err != nil || !ok {
		return nil, ok, err
	}
	return s.build(ctx, base)
}

// build assembles the card from the base row and the five one-to-many blocks. The order
// of the calls is the order of the queries in 07-card.sql; every block is asked by guid,
// so the blocks cannot disagree with each other, and a block with no rows answers empty,
// which the mapping below turns into an absent field.
func (s *Service) build(ctx context.Context, base CardBase) (*Detail, bool, error) {
	teams, err := s.repo.ArenaTeams(ctx, base.ID)
	if err != nil {
		return nil, false, err
	}
	brackets, err := s.repo.ArenaBrackets(ctx, base.ID)
	if err != nil {
		return nil, false, err
	}
	ach, err := s.repo.Achievements(ctx, base.ID)
	if err != nil {
		return nil, false, err
	}
	skillRows, err := s.repo.Skills(ctx, base.ID)
	if err != nil {
		return nil, false, err
	}
	talentRows, err := s.repo.TalentPoints(ctx, base.ID)
	if err != nil {
		return nil, false, err
	}

	d := &Detail{
		ID:    base.ID,
		Name:  base.Name,
		Level: int(base.Level),

		Gender: int(base.Gender),
		Race:   int(base.Race),
		Class:  int(base.Class),

		Skin:        int(base.Skin),
		Face:        int(base.Face),
		HairStyle:   int(base.HairStyle),
		HairColor:   int(base.HairColor),
		FacialStyle: int(base.FacialStyle),

		CreationDate:      rfc3339(base.CreationEpoch),
		Online:            base.Online,
		TimePlayedSeconds: int64(base.TimePlayed),
		LevelTimeSeconds:  int64(base.LevelTime),

		MoneyCopper: int64(base.Money),
		PvP: PvPCounters{
			HonorPoints:      int64(base.TotalHonorPoints),
			HonorPointsToday: int64(base.TodayHonorPoints),
			Kills:            int64(base.TotalKills),
			KillsToday:       int64(base.TodayKills),
		},

		IsBot: base.IsBot,
	}
	d.GenderName = namePtr(catalog.GenderName(base.Gender))
	d.RaceName = namePtr(catalog.RaceName(base.Race))
	d.ClassName = namePtr(catalog.ClassName(base.Class))
	if faction, ok := catalog.FactionOf(base.Race); ok {
		f := string(faction)
		d.Faction = &f
	}

	// logout_time is a unix counter: zero is the server's "no recorded logout", which
	// the contract writes as null (AGENTS.md). A character online right now has zero in
	// this column - the server clears it on login - so lastSeenAt is null for them too.
	if base.LogoutTime != 0 {
		stamp := rfc3339(int64(base.LogoutTime))
		d.LastSeenAt = &stamp
	}

	if base.GuildID != nil {
		guild := &GuildCard{ID: *base.GuildID, IsLeader: base.GuildIsLeader}
		if base.GuildName != nil {
			guild.Name = *base.GuildName
		}
		if base.GuildRank != nil {
			guild.Rank = int(*base.GuildRank)
		}
		if base.GuildRankName != nil {
			name := *base.GuildRankName
			guild.RankName = &name
		}
		d.Guild = guild
	}

	if ach.Count > 0 {
		d.Achievements = &Achievements{Count: ach.Count, Points: ach.Points}
	}

	d.Arena = toArena(teams, brackets)
	d.Skills = toSkills(skillRows)
	d.Talents = toTalents(base.Class, talentRows)

	// The talent groups of the character, read from the two columns of characters.
	// hasSecondBuild is a fact of every row, so it is always reported, false included.
	// activeTalentGroup is 0-based while the specs block numbers a group by its bit,
	// hence the +1; the engine keeps activeTalentGroup < talentGroupsCount (0 violations
	// over the roster, 11-active-spec.sql, 2), so the reported group is one the specs
	// block could name. It may still hold no points, in which case specs has fewer
	// entries than the active one (11-active-spec.sql, 5).
	d.HasSecondBuild = base.TalentGroupsCount > 1
	if d.HasSecondBuild {
		spec := int(base.ActiveTalentGroup) + 1
		d.ActiveSpec = &spec
	}

	if base.BotType != nil {
		code := int(*base.BotType)
		d.BotType = &code
		d.BotTypeName = namePtr(catalog.BotTypeName(*base.BotType))
	}
	return d, true, nil
}

// rfc3339 formats a unix counter the way the contract says: RFC3339 in UTC. It is done
// here rather than in SQL because the text form of a TIMESTAMP column follows the
// server's session time zone, and the application pins none (07-card.sql, 8.1).
func rfc3339(epoch int64) string {
	return time.Unix(epoch, 0).UTC().Format(time.RFC3339)
}

// toArena groups the two arena blocks. The whole block is absent when the character has
// neither a membership nor a rating; each half then answers on its own, because ratings
// without teams exist (the team was disbanded, the stats row stayed) and new recruits
// have a team not yet rated.
func toArena(teams []ArenaTeamRow, brackets []ArenaBracketRow) *ArenaCard {
	if len(teams) == 0 && len(brackets) == 0 {
		return nil
	}
	arena := &ArenaCard{}
	if len(teams) > 0 {
		arena.Teams = make([]ArenaTeamCard, 0, len(teams))
		for _, t := range teams {
			team := ArenaTeamCard{
				ID:        t.ID,
				Name:      t.Name,
				Type:      int(t.Type),
				Rating:    t.Rating,
				IsCaptain: t.IsCaptain,
			}
			bracket, ok := catalog.BracketForTeamType(t.Type)
			team.Bracket = namePtr(string(bracket), ok)
			arena.Teams = append(arena.Teams, team)
		}
	}
	if len(brackets) > 0 {
		arena.Brackets = make([]BracketRating, 0, len(brackets))
		for _, b := range brackets {
			rating := BracketRating{Slot: int(b.Slot), Mmr: b.Mmr, MaxMmr: b.MaxMmr}
			bracket, ok := catalog.BracketForStatsSlot(b.Slot)
			rating.Bracket = namePtr(string(bracket), ok)
			arena.Brackets = append(arena.Brackets, rating)
		}
	}
	return arena
}

// toSkills names every skill row through the dictionary and regroups the list: the
// queries order the rows by skill id, the response presents them by category, ascending
// by its code, and by skill id inside a category. SliceStable is what keeps the second
// key - the rows arrive in skill order already. An id the reference does not know has no
// category, so it sorts after the known ones and keeps its code.
func toSkills(rows []SkillRow) []Skill {
	type entry struct {
		rank  int
		skill Skill
	}
	entries := make([]entry, 0, len(rows))
	for _, row := range rows {
		s := Skill{Skill: int(row.Skill), Value: row.Value, Max: row.Max}
		s.SkillName = namePtr(catalog.SkillName(row.Skill))
		category, ok := catalog.SkillCategory(row.Skill)
		if ok {
			code := int(category)
			s.Category = &code
		}
		s.CategoryName = namePtr(catalog.SkillCategoryName(category))
		entries = append(entries, entry{rank: skillRank(category, ok), skill: s})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].rank < entries[j].rank })
	skills := make([]Skill, len(entries))
	for i, e := range entries {
		skills[i] = e.skill
	}
	return skills
}

// skillRank is the position of a skill's category in the response: by its code, with
// the id that has no known category last.
func skillRank(category uint8, ok bool) int {
	if !ok {
		return math.MaxUint8
	}
	return int(category)
}

// toTalents turns the per-tree sums into the character's builds. The two groups are the
// TAB_1 and TAB_2 bits of specMask, which the query returns as one column each, so a
// build appears as soon as some tree has points in its column: a build no talent row
// belongs to has no column with a non-zero sum. A tree where a build spent nothing is
// left out of that build, and a build with no trees is left out of the block; the block
// itself is absent when the character has no talent rows at all. Rows of the reference
// miss bucket (a nil tab) name no tree and carry no points, so they can name no build -
// the measured roster has none of them.
func toTalents(class uint8, rows []TalentPointRow) *Talents {
	talents := &Talents{}
	for _, bit := range talentSpecBits {
		spec := TalentSpec{Spec: bit}
		for _, row := range rows {
			if row.Tab == nil {
				continue
			}
			points := specPoints(row, bit)
			if points == 0 {
				continue
			}
			tree := TalentTree{Tab: int(*row.Tab), Points: points}
			tree.TreeName = namePtr(catalog.TalentTreeName(class, *row.Tab))
			spec.Trees = append(spec.Trees, tree)
			spec.Points += points
		}
		if len(spec.Trees) > 0 {
			talents.Specs = append(talents.Specs, spec)
		}
	}
	if len(talents.Specs) == 0 {
		return nil
	}
	return talents
}

// talentSpecBits lists the two talent groups in the order the block reports them: the
// TAB_1 bit first, then TAB_2.
var talentSpecBits = []int{1, 2}

// specPoints picks the column of one group out of a tree row.
func specPoints(row TalentPointRow, bit int) int64 {
	if bit == 2 {
		return row.Spec2
	}
	return row.Spec1
}
