package characters

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"acore-api/internal/catalog"
	"acore-api/internal/platform/httpx"
)

// defaultPerPage is the page size when the request does not ask for one; it is a
// product decision recorded in the plan, smaller than the MaxPerPage ceiling.
const defaultPerPage = 50

// sortableFields is the ?sort= allowlist: every field of the response that exists in
// the database. faction is deliberately absent - it is derived from race, and sorting
// by it would mean ordering by a CASE expression the discovery stage never measured.
// guildName sorts by the guild column with the guild-less characters last (NULL order
// in MySQL: first asc, last desc).
var sortableFields = []string{"id", "name", "level", "gender", "race", "class", "isBot", "guildName"}

// Query is a validated list request: parsed pagination, sorting, locale and the
// filter values, all in their Go types. The handler passes it to the service as is.
type Query struct {
	Race    *uint8
	Class   *uint8
	Gender  *uint8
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
		GuildID:   q.GuildID,
		GuildName: q.GuildName,
		Name:      q.Name,
		IsBot:     q.IsBot,
	}
}

// ParseQuery validates the query string. Every rejection produces a human readable
// Russian detail the handler can put into a 400 problem+json as is. A value that is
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
		return nil, fmt.Errorf("параметр %s должен быть целым от %d до %d: %q", name, min, max, raw)
	}
	v := uint8(n)
	return &v, nil
}

func parseGuildIDFilter(raw string) (*int32, error) {
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 {
		return nil, fmt.Errorf("параметр guildId должен быть целым больше нуля: %q", raw)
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
		return nil, fmt.Errorf("параметр guildName не может быть пустым")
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
		return nil, fmt.Errorf("параметр name не может быть пустым")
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
		return nil, fmt.Errorf(`параметр isBot должен быть all, true или false: %q`, raw)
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
