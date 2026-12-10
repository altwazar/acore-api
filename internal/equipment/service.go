package equipment

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/altwazar/acore-api/internal/catalog"
)

// Service answers both equipment routes: resolve the character, read the worn area,
// assemble the answer. The name rule is the game's own and identical to the card
// routes (internal/characters): the by-name route rejects a malformed name with 400
// before the database runs, and an unknown name is a 404.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// characterNamePattern mirrors the rule of the card routes so both by-name endpoints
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

// GetByID and GetByName answer one character's equipment. ok=false is the case of no
// such character (404), a database failure is a real error (500). The locale selects
// the row of item_template_locale for the item names; every other text is either a
// dictionary key or an enUS reference string (02-icon.sql section 8).
func (s *Service) GetByID(ctx context.Context, id int32, locale string) (*Response, bool, error) {
	owner, ok, err := s.repo.CharacterByID(ctx, id)
	if err != nil || !ok {
		return nil, ok, err
	}
	return s.build(ctx, owner, locale)
}

func (s *Service) GetByName(ctx context.Context, name string, locale string) (*Response, bool, error) {
	owner, ok, err := s.repo.CharacterByName(ctx, name)
	if err != nil || !ok {
		return nil, ok, err
	}
	return s.build(ctx, owner, locale)
}

func (s *Service) build(ctx context.Context, owner Owner, locale string) (*Response, bool, error) {
	rows, err := s.repo.Items(ctx, owner.ID, locale)
	if err != nil {
		return nil, false, err
	}
	items := make([]ItemDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toItem(row))
	}
	return &Response{CharacterID: owner.ID, CharacterName: owner.Name, Items: items}, true, nil
}

// toItem decorates the repository row with the dictionary names and drops what the
// item does not have: an empty field is absent from the answer, not null (AGENTS.md).
func toItem(row ItemRow) ItemDTO {
	item := ItemDTO{
		Slot:          int(row.Slot),
		ItemGuid:      int32(row.ItemGuid),
		ItemEntry:     row.ItemEntry,
		Name:          row.Name,
		Icon:          row.Icon,
		Quality:       int(row.Quality),
		InvType:       int(row.InvType),
		ItemClass:     int(row.ItemClass),
		ItemSubclass:  int(row.ItemSubclass),
		ItemLevel:     int(row.ItemLevel),
		RequiredLevel: int(row.RequiredLevel),
		Armor:         int(row.Armor),
		Block:         int(row.Block),
	}
	if name, ok := catalog.EquipmentSlotName(row.Slot); ok {
		item.SlotName = name
	}
	if name, ok := catalog.QualityName(row.Quality); ok {
		item.QualityName = name
	}
	if name, ok := catalog.InventoryTypeName(row.InvType); ok {
		item.InvTypeName = name
	}
	if name, ok := catalog.ItemClassName(row.ItemClass); ok {
		item.ItemClassName = name
	}
	if name, ok := catalog.ItemSubclassName(row.ItemClass, row.ItemSubclass); ok {
		item.ItemSubclassName = name
	}

	if row.MaxDurability > 0 {
		current, max := int(row.Durability), int(row.MaxDurability)
		item.DurabilityCurrent, item.DurabilityMax = &current, &max
	}
	if row.ContainerSlots > 0 {
		cells := int(row.ContainerSlots)
		item.ContainerSlots = &cells
	}

	if len(row.Damages) > 0 {
		item.Damages = make([]DamageDTO, 0, len(row.Damages))
		for _, d := range row.Damages {
			group := DamageDTO{Min: d.Min, Max: d.Max, Type: int(d.Type)}
			if name, ok := catalog.DamageTypeName(d.Type); ok {
				group.TypeName = name
			}
			item.Damages = append(item.Damages, group)
		}
		// Weapon speed belongs to the damages block: delay only means something
		// to an item that swings, and templates without damage keep a filler 1000
		// (03-stats.sql section 2).
		delay := int(row.Delay)
		item.Delay = &delay
	}

	if len(row.Stats) > 0 {
		item.Stats = make([]StatDTO, 0, len(row.Stats))
		for _, st := range row.Stats {
			stat := StatDTO{Type: int(st.Type), Value: int(st.Value)}
			if name, ok := catalog.StatTypeName(st.Type); ok {
				stat.Name = name
			}
			item.Stats = append(item.Stats, stat)
		}
	}

	if len(row.SocketColors) > 0 {
		item.Sockets = make([]SocketDTO, 0, len(row.SocketColors))
		for _, c := range row.SocketColors {
			socket := SocketDTO{Color: int(c)}
			if name, ok := catalog.SocketColorName(c); ok {
				socket.ColorName = name
			}
			item.Sockets = append(item.Sockets, socket)
		}
	}
	if row.SocketBonus != 0 {
		item.SocketBonus = &RefDTO{ID: row.SocketBonus, Name: row.SocketBonusName}
	}

	// The three reference ids are independent (01-sources.sql section 6): an item
	// can carry an applied enchantment and a random suffix at once. A name the
	// reference does not carry leaves the id alone in the answer.
	if row.EnchantID != 0 {
		item.Enchant = &RefDTO{ID: row.EnchantID, Name: row.EnchantName}
	}
	if row.RandomPropertyID != 0 {
		item.RandomProperty = &RefDTO{ID: row.RandomPropertyID, Name: row.PropName}
	}
	if row.Itemset != 0 {
		item.Set = &RefDTO{ID: row.Itemset, Name: row.SetName}
	}

	return item
}
