package talenttrees

import (
	"context"
	"fmt"
	"math/bits"
	"net/url"
	"strconv"

	"acore-api/internal/catalog"
)

// Service answers the catalog: one repository call, the flat node rows folded back
// into trees. The rows arrive ordered by (classMask, tabNumber, row, column), so the
// first row of a tree opens it and the nodes keep the grid order.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// ParseClassFilter reads the optional ?class= filter against the same game id range
// the character list uses: outside 1..11 is a bad request, an id that is in range but
// names no tree (class 10, unused in WotLK) parses and answers an empty list.
func ParseClassFilter(q url.Values) (*uint8, error) {
	raw := q.Get("class")
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseUint(raw, 10, 8)
	if err != nil || n < uint64(catalog.MinClassID) || n > uint64(catalog.MaxClassID) {
		return nil, fmt.Errorf("parameter class must be a whole number from %d to %d: %q",
			catalog.MinClassID, catalog.MaxClassID, raw)
	}
	v := uint8(n)
	return &v, nil
}

// List answers the catalog: every class tree with class == nil, one class's three
// trees with a class. The pet trees (classMask 0) are excluded by the query itself.
func (s *Service) List(ctx context.Context, class *uint8) ([]TreeDTO, error) {
	mask := int32(0)
	if class != nil {
		mask = 1 << (*class - 1)
	}
	rows, err := s.repo.Nodes(ctx, mask)
	if err != nil {
		return nil, err
	}

	trees := make([]TreeDTO, 0, 30)
	nodes := map[int32][]NodeDTO{}
	var order []int32
	for _, row := range rows {
		list, seen := nodes[row.TreeID]
		if !seen {
			order = append(order, row.TreeID)
			trees = append(trees, treeOf(row))
		}
		nodes[row.TreeID] = append(list, nodeOf(row))
	}
	for i, id := range order {
		trees[i].Talents = nodes[id]
	}
	return trees, nil
}

// treeOf builds the tree block of a tree's first row. classMask is a single class
// bit (02-tree-catalog.sql, 2): LOG2(mask) + 1 is the class code of the classes
// dictionary. A mask the dictionary does not know - it would mean a class the server
// does not have - leaves the tree answering its raw mask without a className, the
// general "code without a dictionary name" rule.
func treeOf(row NodeRow) TreeDTO {
	tree := TreeDTO{
		TreeID: row.TreeID,
		Class:  classOfMask(row.ClassMask),
		Tab:    int(row.TabNumber),
		Name:   row.TreeName,
		Icon:   row.TreeIcon,
	}
	if class := uint8(tree.Class); tree.Class > 0 {
		if name, ok := catalog.ClassName(class); ok {
			tree.ClassName = name
		}
		if image, ok := catalog.TalentTreeImage(class, uint8(tree.Tab)); ok {
			tree.Image = image
		}
	}
	return tree
}

// classOfMask decodes the single class bit; 0 (the pet trees, filtered out by the
// query already) and a mask with more than one bit answer 0.
func classOfMask(mask int32) int {
	if mask <= 0 || mask&(mask-1) != 0 {
		return 0
	}
	return bits.TrailingZeros32(uint32(mask)) + 1
}

// nodeOf builds the node block of a repository row. maxRank is the length of the
// filled rank run; requires is absent without a prerequisite, and reqRank 0 is
// normalized to 1 - every such link points at a one-rank talent, so it is the same
// rule, and 0 in the answer would read as "no requirement"
// (02-tree-catalog.sql, 3).
func nodeOf(row NodeRow) NodeDTO {
	node := NodeDTO{
		ID:      row.TalentID,
		Name:    row.TalentName,
		Icon:    row.TalentIcon,
		Row:     int(row.Row),
		Col:     int(row.Col),
		MaxRank: len(row.Ranks),
	}
	if row.ReqTalent != 0 {
		rank := int(row.ReqRank)
		if rank < 1 {
			rank = 1
		}
		node.Requires = []RequireDTO{{TalentID: row.ReqTalent, Rank: rank}}
	}
	node.Ranks = make([]RankDTO, 0, len(row.Ranks))
	for i, r := range row.Ranks {
		node.Ranks = append(node.Ranks, RankDTO{Rank: i + 1, SpellID: r.SpellID, Description: r.Description})
	}
	return node
}
