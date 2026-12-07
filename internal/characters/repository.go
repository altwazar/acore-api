package characters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	gendb "acore-api/db/gen/characters"
)

// Filters are the allowlisted query filters (discovery/endpoint/api/v1/characters/
// README.md). A nil field means "not filtering"; the values themselves were validated
// by the service, the repository only maps them to the generated parameters.
type Filters struct {
	Race    *uint8
	Class   *uint8
	Gender  *uint8
	GuildID *int32
	// GuildName is a search term for a case-insensitive substring of guild.name. The
	// filter used to match the whole name; a name typed out in full here answers the
	// same rows it answered then, and guildId still pins exactly one guild. Like Name,
	// this is the user's term already trimmed - the LIKE pattern is built here, not in
	// the service.
	GuildName *string
	// Name is a search term for a case-insensitive substring of characters.name.
	// It is the user's term, already trimmed: turning it into a LIKE pattern is the
	// repository's job (see likePattern), not the service's.
	Name *string
	// IsBot narrows by the bot rule account.username LIKE 'rndbot%'; nil is "all".
	IsBot *bool
}

// Row is one character as the data layer returns it, before the catalog dictionaries
// turn the numeric codes into keys.
type Row struct {
	ID        int32
	Name      string
	Level     int
	Gender    uint8
	Race      uint8
	Class     uint8
	GuildID   int32
	GuildName string
	HasGuild  bool
	IsBot     bool
}

// Repository is the data access contract of the feature; the production implementation
// calls the sqlc-generated queries, tests use a fake.
type Repository interface {
	Count(ctx context.Context, f Filters) (int64, error)
	// List returns one page ordered by field x order; both come from the allowlist
	// the service validated, the generated query is chosen by an exact switch.
	List(ctx context.Context, f Filters, field, order string, limit, offset int) ([]Row, error)
}

// sqlcRepository implements Repository with the queries generated from
// db/queries/characters/characters.sql.
type sqlcRepository struct{ q *gendb.Queries }

func NewSQLCRepository(q *gendb.Queries) Repository { return &sqlcRepository{q: q} }

func nullInt16(v *uint8) sql.NullInt16 {
	if v == nil {
		return sql.NullInt16{}
	}
	return sql.NullInt16{Int16: int16(*v), Valid: true}
}

func nullInt32(v *int32) sql.NullInt32 {
	if v == nil {
		return sql.NullInt32{}
	}
	return sql.NullInt32{Int32: *v, Valid: true}
}

func nullString(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}

// likePattern turns a search term into the LIKE pattern the queries expect. Both search
// filters come through it - ?name= on characters.name and ?guildName= on guild.name - so the
// escaping is written once. The term is wrapped in %...% (the field is a UI search box, so
// a substring is what the user can type) with the LIKE wildcards of the term itself
// escaped. Escaping matters even though neither a character name nor a guild name contains
// % or _: without it ?name=% would match every row and read like a broken search. The
// backslash is MySQL's default escape character, which stands while NO_BACKSLASH_ESCAPES is
// off the server's sql_mode (measured on the test database,
// discovery/endpoint/api/v1/characters/05-name-filter.sql and 06-guild-filter.sql); the
// integration tests that ask for a bare % answer an empty list, so a server that starts
// running with that mode fails a test instead of quietly widening results.
//
// The case is not folded here: the queries wrap both sides of the LIKE in LOWER, so the
// search is insensitive whatever collation the comparison resolves to - utf8mb4_bin on
// characters.name, utf8mb4_unicode_ci on guild.name.
func likePattern(term *string) *string {
	if term == nil {
		return nil
	}
	var b strings.Builder
	b.WriteByte('%')
	for _, r := range *term {
		switch r {
		case '\\', '%', '_':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('%')
	p := b.String()
	return &p
}

// nullBot maps the filter onto the generated sql.NullString parameter: the query
// compares the boolean LIKE expression with the placeholder, and MySQL coerces '1'/'0'
// to numbers there (the comparison EXECUTE ... USING performed in 02-filters.sql).
func nullBot(v *bool) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	if *v {
		return sql.NullString{String: "1", Valid: true}
	}
	return sql.NullString{String: "0", Valid: true}
}

// commonFilters are the seven WHERE parameters; sqlc generated the same field set in
// every Params struct, so one value serves all seventeen queries. Two of them are LIKE
// patterns built by likePattern (NameLike for characters.name, GuildNameLike for
// guild.name), the rest are plain guarded values that arrive NULL when not filtering.
type commonFilters struct {
	Race          sql.NullInt16
	Class         sql.NullInt16
	Gender        sql.NullInt16
	GuildID       sql.NullInt32
	IsBot         sql.NullString
	NameLike      sql.NullString
	GuildNameLike sql.NullString
}

func filterArgs(f Filters) commonFilters {
	return commonFilters{
		Race:          nullInt16(f.Race),
		Class:         nullInt16(f.Class),
		Gender:        nullInt16(f.Gender),
		GuildID:       nullInt32(f.GuildID),
		IsBot:         nullBot(f.IsBot),
		NameLike:      nullString(likePattern(f.Name)),
		GuildNameLike: nullString(likePattern(f.GuildName)),
	}
}

func (r *sqlcRepository) Count(ctx context.Context, f Filters) (int64, error) {
	c := filterArgs(f)
	return r.q.CountCharacters(ctx, gendb.CountCharactersParams{
		Race:          c.Race,
		Class:         c.Class,
		Gender:        c.Gender,
		GuildID:       c.GuildID,
		GuildNameLike: c.GuildNameLike,
		IsBot:         c.IsBot,
		NameLike:      c.NameLike,
	})
}

// list dispatches to the generated query for the validated (field, order) pair. The
// switch is the second line of the allowlist defense: an unknown field has no branch,
// even though the service rejects it before the repository is called. One branch per
// query is inherent to the design: ORDER BY cannot be a placeholder, so the project
// generated a query per direction instead of building SQL from strings.
//
// The generated parameter and row structs are distinct named types with identical
// fields (sqlc emits one pair per query) and Go has no structural conversion, so the
// asc params are built as the named type and the desc params convert it by name - the
// fields are equal, the conversion is legal. The row copies below are the same
// field-by-field conversion written per query; being explicit lets the compiler check
// the generated code against the feature.
//
//nolint:gocyclo // the branches are the allowlist
func (r *sqlcRepository) List(ctx context.Context, f Filters, field, order string, limit, offset int) ([]Row, error) {
	c := filterArgs(f)
	lim, off := int32(limit), int32(offset)
	asc := order != "desc"

	switch field {
	case "id":
		p := gendb.ListCharactersByIDAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByIDAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByIDDesc(ctx, gendb.ListCharactersByIDDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "name":
		p := gendb.ListCharactersByNameAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByNameAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByNameDesc(ctx, gendb.ListCharactersByNameDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "level":
		p := gendb.ListCharactersByLevelAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByLevelAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByLevelDesc(ctx, gendb.ListCharactersByLevelDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "gender":
		p := gendb.ListCharactersByGenderAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByGenderAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByGenderDesc(ctx, gendb.ListCharactersByGenderDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "race":
		p := gendb.ListCharactersByRaceAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByRaceAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByRaceDesc(ctx, gendb.ListCharactersByRaceDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "class":
		p := gendb.ListCharactersByClassAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByClassAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByClassDesc(ctx, gendb.ListCharactersByClassDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "isBot":
		p := gendb.ListCharactersByIsBotAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByIsBotAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByIsBotDesc(ctx, gendb.ListCharactersByIsBotDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	case "guildName":
		p := gendb.ListCharactersByGuildNameAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
		if asc {
			rows, err := r.q.ListCharactersByGuildNameAsc(ctx, p)
			if err != nil {
				return nil, err
			}
			out := make([]Row, 0, len(rows))
			for _, row := range rows {
				out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
			}
			return out, nil
		}
		rows, err := r.q.ListCharactersByGuildNameDesc(ctx, gendb.ListCharactersByGuildNameDescParams(p))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, row := range rows {
			out = append(out, Row{ID: int32(row.ID), Name: row.Name, Level: int(row.Level), Gender: row.Gender, Race: row.Race, Class: row.Class, GuildID: row.GuildID.Int32, GuildName: row.GuildName.String, HasGuild: row.GuildID.Valid, IsBot: boolFromExpr(row.IsBot)})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("репозиторий не поддерживает сортировку по %q", field)
	}
}

// boolFromExpr reads the (a.username LIKE 'rndbot%') expression. sqlc types the
// computed column as interface{}; the driver answers a MySQL boolean expression with
// int64 0/1, the other cases keep the converter honest about what the driver could
// send instead.
func boolFromExpr(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case int32:
		return x != 0
	case int:
		return x != 0
	case uint64:
		return x != 0
	case []byte:
		return len(x) > 0 && x[0] != '0'
	case string:
		return x != "" && x != "0"
	default:
		return false
	}
}
