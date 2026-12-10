package talents

import (
	"context"
	"database/sql"
	"errors"

	gendb "github.com/altwazar/acore-api/db/gen/talents"
)

// Owner is the character a talents answer belongs to, with the two columns that
// answer hasSecondBuild/activeSpec (the same three the card reads, 11-active-spec.sql).
type Owner struct {
	ID                int32
	Name              string
	Class             uint8
	TalentGroupsCount uint8
	ActiveTalentGroup uint8
}

// TalentRow is the repository's view of one learned talent: the spell the character
// has (its learned rank), the specMask bits it belongs to and the reference's place
// of that spell - talent id, tree, position, learned rank and the talent's highest
// rank. The service groups the rows into builds and trees; it computes no sums
// itself beyond adding rank up (one row costs its rank, 01-character-talents.sql, 1).
type TalentRow struct {
	Spell     uint32
	SpecMask  uint8
	TalentID  uint32
	Tab       uint8
	TalentRow uint8
	TalentCol uint8
	Rank      uint8
	MaxRank   uint8
}

// Repository is the data layer of the feature: the character lookup of the two routes
// and the single joined talents query. The lookups answer ok=false for a character
// that does not exist (sql.ErrNoRows is a miss, not an error), mirroring the card and
// equipment routes; the talents query answers an empty slice for a character that has
// learned nothing.
type Repository interface {
	CharacterByID(ctx context.Context, id int32) (Owner, bool, error)
	CharacterByName(ctx context.Context, name string) (Owner, bool, error)
	Talents(ctx context.Context, characterID int32) ([]TalentRow, error)
}

type sqlcRepository struct{ q *gendb.Queries }

func NewSQLCRepository(q *gendb.Queries) Repository { return &sqlcRepository{q: q} }

func (r *sqlcRepository) CharacterByID(ctx context.Context, id int32) (Owner, bool, error) {
	row, err := r.q.GetTalentCharacterByID(ctx, uint32(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Owner{}, false, nil
		}
		return Owner{}, false, err
	}
	return ownerOf(row.ID, row.Name, row.Class, row.Talentgroupscount, row.Activetalentgroup), true, nil
}

func (r *sqlcRepository) CharacterByName(ctx context.Context, name string) (Owner, bool, error) {
	row, err := r.q.GetTalentCharacterByName(ctx, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Owner{}, false, nil
		}
		return Owner{}, false, err
	}
	return ownerOf(row.ID, row.Name, row.Class, row.Talentgroupscount, row.Activetalentgroup), true, nil
}

func ownerOf(id uint32, name string, class, groups, active uint8) Owner {
	return Owner{ID: int32(id), Name: name, Class: class, TalentGroupsCount: groups, ActiveTalentGroup: active}
}

func (r *sqlcRepository) Talents(ctx context.Context, characterID int32) ([]TalentRow, error) {
	rows, err := r.q.ListCharacterTalents(ctx, uint32(characterID))
	if err != nil {
		return nil, err
	}
	out := make([]TalentRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, TalentRow{
			Spell:     row.Spell,
			SpecMask:  row.Specmask,
			TalentID:  uint32(row.TalentID),
			Tab:       row.Tab,
			TalentRow: row.TalentRow,
			TalentCol: row.TalentCol,
			Rank:      row.TalentRank,
			// max_rank is COUNT(*) over the reference rows of the talent id: at most
			// five, the generated int64 cannot overflow the cast (02, 1).
			MaxRank: uint8(row.MaxRank),
		})
	}
	return out, nil
}
