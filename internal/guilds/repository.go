package guilds

import (
	"context"

	gendb "github.com/altwazar/acore-api/db/gen/guilds"
)

// Row is one guild as the data layer returns it: the two columns of the
// directory, no codes to translate through internal/catalog.
type Row struct {
	ID   int32
	Name string
}

// Repository is the data access contract of the feature; the production
// implementation calls the sqlc-generated query, tests use a fake. There is one
// method because there is one order to serve: the directory is always the whole
// guild table ordered by name (db/queries/guilds/guilds.sql), so there is no
// filter allowlist and no per-field query switch like in characters.
type Repository interface {
	// ListNames returns every guild ordered by guild.name (utf8mb4_unicode_ci:
	// insensitive to case and diacritics) with guildid as the tiebreaker.
	ListNames(ctx context.Context) ([]Row, error)
}

// sqlcRepository implements Repository with the query generated from
// db/queries/guilds/guilds.sql.
type sqlcRepository struct{ q *gendb.Queries }

func NewSQLCRepository(q *gendb.Queries) Repository { return &sqlcRepository{q: q} }

func (r *sqlcRepository) ListNames(ctx context.Context) ([]Row, error) {
	rows, err := r.q.ListGuildNames(ctx)
	if err != nil {
		return nil, err
	}
	// The explicit copy checks the generated row against the feature's Row; sqlc
	// types int unsigned guildid as uint32, and the int32 conversion is the one
	// the character queries already perform for characters.guid and guildid
	// (db/gen/characters, characters.GuildRef) - guildids above 2^31 do not occur
	// on the server, and ?guildId= validates the same int32 range.
	out := make([]Row, 0, len(rows))
	for _, row := range rows {
		out = append(out, Row{ID: int32(row.ID), Name: row.Name})
	}
	return out, nil
}
