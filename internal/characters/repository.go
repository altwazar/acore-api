package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	gendb "github.com/altwazar/acore-api/db/gen/characters"
	"github.com/altwazar/acore-api/internal/catalog"
)

// Filters are the allowlisted query filters (discovery/endpoint/api/v1/characters/
// README.md). A nil field means "not filtering"; the values themselves were validated
// by the service, the repository only maps them to the generated parameters.
type Filters struct {
	Race   *uint8
	Class  *uint8
	Gender *uint8
	// Faction narrows the roster to one faction. The column does not exist: the queries
	// read this as the flag of a CASE over the race sets (repository.nullFaction).
	Faction *catalog.Faction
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

	// The card blocks (stage 9): the base row plus one call per one-to-many block,
	// exactly the seven measured queries of 07-card.sql. The base lookup answers ok=false
	// for an unknown guid or name; the block queries answer empty slices for a character
	// without rows, so the service only distinguishes "no character" from "no data".
	CardBaseByID(ctx context.Context, id int32) (CardBase, bool, error)
	CardBaseByName(ctx context.Context, name string) (CardBase, bool, error)
	ArenaTeams(ctx context.Context, id int32) ([]ArenaTeamRow, error)
	ArenaBrackets(ctx context.Context, id int32) ([]ArenaBracketRow, error)
	Achievements(ctx context.Context, id int32) (AchievementsRow, error)
	Skills(ctx context.Context, id int32) ([]SkillRow, error)
	TalentPoints(ctx context.Context, id int32) ([]TalentPointRow, error)
}

// CardBase is the base row of the card: everything one row of characters (joined with
// account, playerbots_account_type and the three guild tables) says about a character,
// before the dictionaries and the formatting turn it into a response. The pointer
// fields are the LEFT JOIN misses: no bot type row, no guild. CreationEpoch is the
// UNIX_TIMESTAMP of creation_date - the epoch, not the column, because the column's
// text form follows the server session zone (07-card.sql, 8.1). TalentGroupsCount and
// ActiveTalentGroup are the two talent group columns of characters: how many talent
// groups the character has at all, and the 0-based index of the one it stands in
// (11-active-spec.sql, 1).
type CardBase struct {
	ID                int32
	Name              string
	Level             uint8
	Gender            uint8
	Race              uint8
	Class             uint8
	Skin              uint8
	Face              uint8
	HairStyle         uint8
	HairColor         uint8
	FacialStyle       uint8
	CreationEpoch     int64
	Online            bool
	LogoutTime        uint32
	TimePlayed        uint32
	LevelTime         uint32
	Money             uint32
	TotalHonorPoints  uint32
	TodayHonorPoints  uint32
	TotalKills        uint32
	TodayKills        uint16
	TalentGroupsCount uint8
	ActiveTalentGroup uint8
	IsBot             bool
	BotType           *uint8
	GuildID           *int32
	GuildName         *string
	GuildRank         *uint8
	GuildRankName     *string
	GuildIsLeader     bool
}

// ArenaTeamRow is one membership joined with its team.
type ArenaTeamRow struct {
	ID        int32
	Name      string
	Type      uint8
	Rating    int
	IsCaptain bool
}

// ArenaBracketRow is one character_arena_stats row.
type ArenaBracketRow struct {
	Slot   uint8
	Mmr    int
	MaxMmr int
}

// AchievementsRow is the count and the reference points of one character; the count
// is zero exactly when the character has no achievement rows.
type AchievementsRow struct {
	Count  int64
	Points int64
}

// SkillRow is one character_skills row; the labels are added by the service.
type SkillRow struct {
	Skill uint16
	Value int
	Max   int
}

// TalentPointRow is one talent tree of the character and the points each of the two
// talent groups has spent in it, summed over aowow_talents.rank. The two columns are
// the TAB_1 and TAB_2 bits of specMask, so one row of storage can feed both sums.
// Tab is nil for the LEFT JOIN miss bucket: talent rows whose spell the reference does
// not know, which have no tree and, with no rank, no points either.
type TalentPointRow struct {
	Tab   *uint8
	Spec1 int64
	Spec2 int64
}

// sqlcRepository implements Repository with the queries generated from
// db/queries/characters/characters.sql (the list) and db/queries/characters/card.sql
// (the card blocks).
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

// nullFaction maps the faction onto the flag the queries read: the CASE picks the race set of
// Alliance for '1' and the one of Horde for '0', and NULL means "not filtering". The value is a
// string because that is what the prepared placeholder of the CASE comparison carries (the same
// shape as nullBot: MySQL coerces '1'/'0' to a number in the comparison). The two race sets live
// in the query text, not here - internal/catalog/races.go is their Go counterpart and
// TestFactionRaceSetsMatchTheCatalog keeps the two in step.
func nullFaction(v *catalog.Faction) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	switch *v {
	case catalog.FactionAlliance:
		return sql.NullString{String: "1", Valid: true}
	case catalog.FactionHorde:
		return sql.NullString{String: "0", Valid: true}
	default:
		// The parser only produces the two catalog values, so this is unreachable through
		// the HTTP layer. A value that is neither '1' nor '0' leaves the CASE without a
		// branch, so the row matches nothing: an unknown faction is an empty selection
		// rather than a silently disabled filter.
		return sql.NullString{String: "-1", Valid: true}
	}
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

// commonFilters are the eight WHERE parameters; sqlc generated the same field set in
// every Params struct, so one value serves all seventeen queries. Two of them are LIKE
// patterns built by likePattern (NameLike for characters.name, GuildNameLike for
// guild.name), the rest are plain guarded values that arrive NULL when not filtering.
type commonFilters struct {
	Race          sql.NullInt16
	Class         sql.NullInt16
	Gender        sql.NullInt16
	Faction       sql.NullString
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
		Faction:       nullFaction(f.Faction),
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
		Faction:       c.Faction,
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
		p := gendb.ListCharactersByIDAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByNameAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByLevelAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByGenderAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByRaceAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByClassAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByIsBotAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		p := gendb.ListCharactersByGuildNameAscParams{Race: c.Race, Class: c.Class, Gender: c.Gender, Faction: c.Faction, GuildID: c.GuildID, GuildNameLike: c.GuildNameLike, IsBot: c.IsBot, NameLike: c.NameLike, Limit: lim, Offset: off}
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
		return nil, fmt.Errorf("the repository does not support sorting by %q", field)
	}
}

// cardBase turns the generated row into the feature's base record. Both base queries
// answer identical field sets in two distinct named structs, so the by-name row is
// converted to the by-id type by name - the same conversion the list params use, and
// the reason the mapping below is written once.
func cardBase(row gendb.GetCharacterCardByIDRow) CardBase {
	base := CardBase{
		ID:                int32(row.ID),
		Name:              row.Name,
		Level:             row.Level,
		Gender:            row.Gender,
		Race:              row.Race,
		Class:             row.Class,
		Skin:              row.Skin,
		Face:              row.Face,
		HairStyle:         row.Hairstyle,
		HairColor:         row.Haircolor,
		FacialStyle:       row.Facialstyle,
		CreationEpoch:     row.CreationTs,
		Online:            row.Online != 0,
		LogoutTime:        row.LogoutTime,
		TimePlayed:        row.Totaltime,
		LevelTime:         row.Leveltime,
		Money:             row.Money,
		TotalHonorPoints:  row.Totalhonorpoints,
		TodayHonorPoints:  row.Todayhonorpoints,
		TotalKills:        row.Totalkills,
		TodayKills:        row.Todaykills,
		TalentGroupsCount: row.Talentgroupscount,
		ActiveTalentGroup: row.Activetalentgroup,
		IsBot:             boolFromExpr(row.IsBot),
		GuildIsLeader:     row.GuildIsLeader != 0,
	}
	if row.BotType.Valid {
		v := uint8(row.BotType.Int16)
		base.BotType = &v
	}
	if row.GuildID.Valid {
		v := row.GuildID.Int32
		base.GuildID = &v
	}
	if row.GuildName.Valid {
		v := row.GuildName.String
		base.GuildName = &v
	}
	if row.GuildRank.Valid {
		v := uint8(row.GuildRank.Int16)
		base.GuildRank = &v
	}
	if row.GuildRankName.Valid {
		v := row.GuildRankName.String
		base.GuildRankName = &v
	}
	return base
}

// CardBaseByID reads the base row by guid. ok=false means the character does not
// exist: sql.ErrNoRows is a miss the service turns into 404, not an error.
func (r *sqlcRepository) CardBaseByID(ctx context.Context, id int32) (CardBase, bool, error) {
	row, err := r.q.GetCharacterCardByID(ctx, uint32(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CardBase{}, false, nil
		}
		return CardBase{}, false, err
	}
	return cardBase(row), true, nil
}

// CardBaseByName reads the base row by the whole name, case insensitively. The route
// has already rejected anything that is not one to twelve Latin letters, so a miss is
// an unknown character rather than a malformed request.
func (r *sqlcRepository) CardBaseByName(ctx context.Context, name string) (CardBase, bool, error) {
	row, err := r.q.GetCharacterCardByName(ctx, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CardBase{}, false, nil
		}
		return CardBase{}, false, err
	}
	// The two row structs are identical, so one mapper serves both.
	return cardBase(gendb.GetCharacterCardByIDRow(row)), true, nil
}

func (r *sqlcRepository) ArenaTeams(ctx context.Context, id int32) ([]ArenaTeamRow, error) {
	rows, err := r.q.ListCharacterArenaTeams(ctx, uint32(id))
	if err != nil {
		return nil, err
	}
	out := make([]ArenaTeamRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, ArenaTeamRow{
			ID:        int32(row.ID),
			Name:      row.Name,
			Type:      row.Type,
			Rating:    int(row.Rating),
			IsCaptain: row.IsCaptain != 0,
		})
	}
	return out, nil
}

func (r *sqlcRepository) ArenaBrackets(ctx context.Context, id int32) ([]ArenaBracketRow, error) {
	rows, err := r.q.ListCharacterArenaBrackets(ctx, uint32(id))
	if err != nil {
		return nil, err
	}
	out := make([]ArenaBracketRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, ArenaBracketRow{Slot: row.Slot, Mmr: int(row.Mmr), MaxMmr: int(row.Maxmmr)})
	}
	return out, nil
}

func (r *sqlcRepository) Achievements(ctx context.Context, id int32) (AchievementsRow, error) {
	row, err := r.q.GetCharacterAchievements(ctx, uint32(id))
	if err != nil {
		return AchievementsRow{}, err
	}
	return AchievementsRow{Count: row.Total, Points: row.Points}, nil
}

func (r *sqlcRepository) Skills(ctx context.Context, id int32) ([]SkillRow, error) {
	rows, err := r.q.ListCharacterSkills(ctx, uint32(id))
	if err != nil {
		return nil, err
	}
	out := make([]SkillRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, SkillRow{Skill: row.Skill, Value: int(row.Value), Max: int(row.Max)})
	}
	return out, nil
}

// TalentPoints reads the points per tree and per talent group. A NULL tab is the bucket
// of talent rows whose spell the aowow reference does not know: it has no tree and
// contributes no points, and the service drops it.
func (r *sqlcRepository) TalentPoints(ctx context.Context, id int32) ([]TalentPointRow, error) {
	rows, err := r.q.ListCharacterTalentPoints(ctx, uint32(id))
	if err != nil {
		return nil, err
	}
	out := make([]TalentPointRow, 0, len(rows))
	for _, row := range rows {
		var tab *uint8
		if row.Tab.Valid {
			v := uint8(row.Tab.Int16)
			tab = &v
		}
		out = append(out, TalentPointRow{Tab: tab, Spec1: row.Spec1Points, Spec2: row.Spec2Points})
	}
	return out, nil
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
