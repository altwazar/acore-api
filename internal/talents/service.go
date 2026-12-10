package talents

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/altwazar/acore-api/internal/catalog"
)

// Service answers both talents routes: resolve the character, read the learned
// talents, split them into the two builds. The name rule is the game's own and
// identical to the card and equipment routes: the by-name route rejects a malformed
// name with 400 before the database runs, and an unknown name is a 404.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// characterNamePattern mirrors the rule of the card routes so all by-name endpoints
// answer the same 400 for the same input.
var characterNamePattern = regexp.MustCompile(`^[A-Za-z]{1,12}$`)

// ParsePathID reads the {id} path parameter, exactly like the card route: a route to a
// character that cannot exist is a mistake in the request itself.
func ParsePathID(raw string) (int32, error) {
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("a character id must be a whole number greater than zero: %q", raw)
	}
	return int32(n), nil
}

// ParsePathName reads the {name} path parameter; the case is kept as typed, the query
// folds it on both sides.
func ParsePathName(raw string) (string, error) {
	if !characterNamePattern.MatchString(raw) {
		return "", fmt.Errorf("a character name is one to twelve Latin letters: %q", raw)
	}
	return raw, nil
}

// GetByID and GetByName answer one character's talents. ok=false is the case of no
// such character (404), a database failure is a real error (500). A character with no
// talent rows is found and answers an empty specs list.
func (s *Service) GetByID(ctx context.Context, id int32) (*Response, bool, error) {
	owner, ok, err := s.repo.CharacterByID(ctx, id)
	if err != nil || !ok {
		return nil, ok, err
	}
	return s.build(ctx, owner)
}

func (s *Service) GetByName(ctx context.Context, name string) (*Response, bool, error) {
	owner, ok, err := s.repo.CharacterByName(ctx, name)
	if err != nil || !ok {
		return nil, ok, err
	}
	return s.build(ctx, owner)
}

func (s *Service) build(ctx context.Context, owner Owner) (*Response, bool, error) {
	rows, err := s.repo.Talents(ctx, owner.ID)
	if err != nil {
		return nil, false, err
	}
	resp := &Response{
		CharacterID:    owner.ID,
		CharacterName:  owner.Name,
		Class:          int(owner.Class),
		HasSecondBuild: owner.TalentGroupsCount > 1,
		Specs:          []SpecDTO{},
	}
	if name, ok := catalog.ClassName(owner.Class); ok {
		resp.ClassName = name
	}
	// The same reading as the card's activeSpec: the group column is 0-based while
	// the specs are numbered by their bit, hence the +1; the engine keeps
	// activeTalentGroup < talentGroupsCount (11-active-spec.sql), so the active
	// group is always one of the two bits.
	active := int(owner.ActiveTalentGroup) + 1
	if resp.HasSecondBuild {
		resp.ActiveSpec = &active
	}
	resp.Specs = toSpecs(rows, active)
	return resp, true, nil
}

// toSpecs splits the learned talents into the two builds. The two groups are the
// TAB_1 and TAB_2 bits of specMask: a row with bit 3 belongs to both builds and is
// copied into both, and a build appears as soon as one row carries its bit. A tree
// appears inside a build as soon as the build has a talent in it; the rows arrive
// ordered by (tab, row, col), so the first row of a tree opens it and the talents
// inside it keep the tree order. One stored row is one talent at its highest rank
// (01-character-talents.sql, 1), so no de-duplication is needed.
func toSpecs(rows []TalentRow, active int) []SpecDTO {
	specs := make([]SpecDTO, 0, 2)
	for _, bit := range specBits {
		var spec *SpecDTO
		var trees []*TreeDTO
		treesByTab := map[uint8]*TreeDTO{}
		for _, row := range rows {
			if row.SpecMask&uint8(bit) == 0 {
				continue
			}
			if spec == nil {
				spec = &SpecDTO{Spec: bit, Active: active == bit}
			}
			tree, ok := treesByTab[row.Tab]
			if !ok {
				tree = &TreeDTO{Tab: int(row.Tab), Talents: []TalentDTO{}}
				treesByTab[row.Tab] = tree
				trees = append(trees, tree)
			}
			rank := int(row.Rank)
			tree.Points += rank
			spec.Points += rank
			tree.Talents = append(tree.Talents, TalentDTO{
				TalentID: int32(row.TalentID),
				SpellID:  row.Spell,
				Rank:     rank,
				MaxRank:  int(row.MaxRank),
			})
		}
		if spec == nil {
			continue
		}
		spec.Trees = make([]TreeDTO, 0, len(trees))
		for _, tree := range trees {
			spec.Trees = append(spec.Trees, *tree)
		}
		specs = append(specs, *spec)
	}
	return specs
}

// specBits lists the two talent builds in the order the answer reports them: the
// TAB_1 bit first, then TAB_2, the same order as the card's talents block.
var specBits = []int{1, 2}
