package talenttrees

import (
	"context"
	"database/sql"
	"fmt"
	"math/bits"
	"net/url"
	"regexp"
	"sort"
	"strconv"

	"github.com/altwazar/acore-api/internal/catalog"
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
// locale travels to the repository, where it selects the aowow loc column of the
// texts (the query falls an empty cell back to loc0 - on this server the loc
// columns are empty, so every locale answers the enUS text today).
func (s *Service) List(ctx context.Context, class *uint8, locale string) ([]TreeDTO, error) {
	mask := int32(0)
	if class != nil {
		mask = 1 << (*class - 1)
	}
	rows, err := s.repo.Nodes(ctx, mask, locale)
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
	if err := s.attachSpellData(ctx, trees); err != nil {
		return nil, err
	}
	return trees, nil
}

// spellTokenRe catches the spell-qualified substitution tokens of the rank
// descriptions ($67s1, $7001d, $53817m1): the digits after $ are the referenced
// spell id. It is the only $-form that starts with a digit - every other code
// starts with a letter, '<', '{' or '/' (05-spelldata.sql, 1 and 5), so the digit
// run cannot catch a false positive.
var spellTokenRe = regexp.MustCompile(`\$[0-9]+`)

// attachSpellData fills every tree's spellData map. The map closes over the tokens
// it answers: its keys are the tree's rank spells plus every id its descriptions
// name in a $NNNN token - one hop of closure, the referenced spells' own
// descriptions are never shown, so their tokens are not followed
// (05-spelldata.sql, 5). One repository read over the union of all trees' ids,
// then the rows are distributed back per tree.
func (s *Service) attachSpellData(ctx context.Context, trees []TreeDTO) error {
	if len(trees) == 0 {
		return nil
	}
	perTree := make([]map[int32]bool, len(trees))
	union := map[int32]bool{}
	for i, tree := range trees {
		ids := map[int32]bool{}
		for _, node := range tree.Talents {
			for _, rank := range node.Ranks {
				ids[rank.SpellID] = true
				for _, tok := range spellTokenRe.FindAllString(rank.Description, -1) {
					// int32 overflow is unreachable: dbc_spell ids are int32 and every
					// id the token can name that parses goes through the read anyway.
					if id, err := strconv.ParseInt(tok[1:], 10, 32); err == nil && id > 0 {
						ids[int32(id)] = true
					}
				}
			}
		}
		perTree[i] = ids
		for id := range ids {
			union[id] = true
		}
	}

	spellIDs := make([]int32, 0, len(union))
	for id := range union {
		spellIDs = append(spellIDs, id)
	}
	sort.Slice(spellIDs, func(i, j int) bool { return spellIDs[i] < spellIDs[j] })

	rows, err := s.repo.SpellData(ctx, spellIDs)
	if err != nil {
		return err
	}
	byID := make(map[int32]SpellDataDTO, len(rows))
	for _, row := range rows {
		byID[row.ID] = spellDataOf(row)
	}
	for i := range trees {
		data := make(map[string]SpellDataDTO, len(perTree[i]))
		for id := range perTree[i] {
			// A referenced id without a dbc_spell row drops out: the reference data
			// can age, and one dangling token must not cost the whole tree
			// (the fixtures close completely, 04-verify-fixtures.sql, 9).
			if d, ok := byID[id]; ok {
				data[strconv.Itoa(int(id))] = d
			}
		}
		trees[i].SpellData = data
	}
	return nil
}

// spellDataOf shapes one raw row. durationMs is dbc_spellduration.baseTime verbatim
// (the join answered 0 for durationId 0 - no id 0 row exists, 05-spelldata.sql, 3);
// the three effect slots keep the fixed DBC order - effects[i] is effect(i+1), the
// slot the $s(i+1) code reads - and an empty slot keeps its place with effectId 0,
// because the order the codes appear in the sentence need not be the slot order
// (05, 2). The offsets stay unapplied: basePoints and procChance travel as stored.
func spellDataOf(row SpellRow) SpellDataDTO {
	return SpellDataDTO{
		DurationMs:  row.DurationMs,
		ProcChance:  row.Procchance,
		ProcCharges: row.Proccharges,
		Effects: []EffectDTO{
			effectOf(row.Effect1id, row.Effect1auraid, row.Effect1basepoints, row.Effect1diesides,
				row.Effect1periode, row.Effect1miscvalue, row.Effect1miscvalueb,
				row.Effect1triggerspell, row.Effect1chaintarget, row.Radius1Min, row.Radius1Max),
			effectOf(row.Effect2id, row.Effect2auraid, row.Effect2basepoints, row.Effect2diesides,
				row.Effect2periode, row.Effect2miscvalue, row.Effect2miscvalueb,
				row.Effect2triggerspell, row.Effect2chaintarget, row.Radius2Min, row.Radius2Max),
			effectOf(row.Effect3id, row.Effect3auraid, row.Effect3basepoints, row.Effect3diesides,
				row.Effect3periode, row.Effect3miscvalue, row.Effect3miscvalueb,
				row.Effect3triggerspell, row.Effect3chaintarget, row.Radius3Min, row.Radius3Max),
		},
	}
}

// effectOf reads the radius only when the LEFT JOIN found a dbc_spellradius row -
// a zero radiusId has no row to find (05, 4) - and radiusMaxYards only when the row
// spans a range; every radius row of the catalog has min == max, the one range row
// of the table is referenced by no talent spell (05, 4).
func effectOf(effectID, auraID, basePoints, dieSides, periode, miscValue, miscValueB,
	triggerSpell, chainTarget int32, radiusMin, radiusMax sql.NullFloat64) EffectDTO {
	effect := EffectDTO{
		EffectID:       effectID,
		AuraID:         auraID,
		BasePoints:     basePoints,
		DieSides:       dieSides,
		PeriodeMs:      periode,
		MiscValue:      miscValue,
		MiscValueB:     miscValueB,
		TriggerSpellID: triggerSpell,
		ChainTarget:    chainTarget,
	}
	if radiusMin.Valid {
		effect.RadiusYards = &radiusMin.Float64
		if radiusMax.Valid && radiusMax.Float64 != radiusMin.Float64 {
			effect.RadiusMaxYards = &radiusMax.Float64
		}
	}
	return effect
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
