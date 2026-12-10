package talenttrees

import (
	"context"

	gendb "github.com/altwazar/acore-api/db/gen/talenttrees"
	"github.com/altwazar/acore-api/internal/catalog"
)

// Rank is one filled rank of a node: the spell of that rank and its tooltip text
// (already unwrapped from the NULL of the LEFT JOIN, description_loc0 can be an
// empty string but the fixtures carry one for every rank spell, 04 §2).
type Rank struct {
	SpellID     int32
	Description string
}

// NodeRow is the repository's view of one catalog row: the tree the row belongs to
// and the node it carries, with the nullable texts unwrapped and the five rank
// columns folded into ranks, head-first like the database fills them
// (02-tree-catalog.sql, 1 - there are no rank holes). The service only groups the
// rows into trees and shapes the JSON.
type NodeRow struct {
	TreeID    int32
	ClassMask int32
	TabNumber int32
	TreeName  string
	TreeIcon  string

	TalentID   int32
	Row        int32
	Col        int32
	ReqTalent  int32
	ReqRank    int32
	TalentName string
	TalentIcon string
	Ranks      []Rank
}

// Repository is the data layer of the feature: one flat query, one row per node,
// the same shape the equipment answer folds into items. classMask 0 means "no
// filter" - the query repeats the parameter in the two places of its WHERE clause
// (db/queries/talenttrees/talenttrees.sql). locale selects the aowow loc column of
// the tree/node names and rank descriptions (catalog.AowowLocIndex, computed here
// where the SQL shape is known; the query falls an empty cell back to loc0).
// SpellData reads the substitution data of the spell ids the service collected
// (rank spells plus their $NNNN closure).
type Repository interface {
	Nodes(ctx context.Context, classMask int32, locale string) ([]NodeRow, error)
	SpellData(ctx context.Context, ids []int32) ([]SpellRow, error)
}

// SpellRow is the generated row of ListSpellData used as-is: plain int32 columns
// plus the NULL-wrapped radii of the three LEFT JOINs to dbc_spellradius (the
// table has no id 0 row - 05-spelldata.sql, 4).
type SpellRow = gendb.ListSpellDataRow

type sqlcRepository struct{ q *gendb.Queries }

func NewSQLCRepository(q *gendb.Queries) Repository { return &sqlcRepository{q: q} }

func (r *sqlcRepository) SpellData(ctx context.Context, ids []int32) ([]SpellRow, error) {
	return r.q.ListSpellData(ctx, ids)
}

func (r *sqlcRepository) Nodes(ctx context.Context, classMask int32, locale string) ([]NodeRow, error) {
	rows, err := r.q.ListTalentTreeNodes(ctx, gendb.ListTalentTreeNodesParams{
		LocIndex:  catalog.AowowLocIndex(locale),
		ClassMask: classMask,
	})
	if err != nil {
		return nil, err
	}
	out := make([]NodeRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, nodeRow(row))
	}
	return out, nil
}

// nodeRow unfolds the generated row: the NULL wrappers of the tree/node names and
// of the rank descriptions become empty strings, and the rank spells - a filled
// head-first run of rank1..rank5 - become the ranks list.
func nodeRow(row gendb.ListTalentTreeNodesRow) NodeRow {
	node := NodeRow{
		TreeID:     row.TreeID,
		ClassMask:  row.ClassMask,
		TabNumber:  row.TabNumber,
		TreeName:   row.TreeName.String,
		TreeIcon:   row.TreeIcon,
		TalentID:   row.TalentID,
		Row:        row.TalentRow,
		Col:        row.TalentCol,
		ReqTalent:  row.ReqTalent,
		ReqRank:    row.ReqRank,
		TalentName: row.TalentName.String,
		TalentIcon: row.TalentIcon,
	}
	spells := [5]int32{row.Rank1, row.Rank2, row.Rank3, row.Rank4, row.Rank5}
	texts := [5]string{
		row.Description1.String, row.Description2.String, row.Description3.String,
		row.Description4.String, row.Description5.String,
	}
	for i, spell := range spells {
		if spell == 0 {
			break
		}
		node.Ranks = append(node.Ranks, Rank{SpellID: spell, Description: texts[i]})
	}
	return node
}
