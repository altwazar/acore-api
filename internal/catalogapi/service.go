package catalogapi

import (
	"github.com/altwazar/acore-api/internal/catalog"
)

// Service answers the reference dictionaries from internal/catalog. It is thin on
// purpose: the data is static, the service only turns the catalog entries into the
// contract DTOs. The lists come out of catalog sorted by code.
type Service struct{}

func NewService() *Service { return &Service{} }

// Races are the ten playable races with the faction derived from each race.
func (s *Service) Races() []RaceDTO {
	entries := catalog.Races()
	out := make([]RaceDTO, len(entries))
	for i, e := range entries {
		out[i] = RaceDTO{Code: int(e.Code), Name: e.Name, Faction: string(e.Faction)}
	}
	return out
}

// Classes are the ten playable classes (code 10 unused in WotLK, absent).
func (s *Service) Classes() []EntryDTO {
	entries := catalog.Classes()
	out := make([]EntryDTO, len(entries))
	for i, e := range entries {
		out[i] = EntryDTO{Code: int(e.Code), Name: e.Name}
	}
	return out
}

// Genders are the two gender codes of characters.gender.
func (s *Service) Genders() []EntryDTO {
	entries := catalog.Genders()
	out := make([]EntryDTO, len(entries))
	for i, e := range entries {
		out[i] = EntryDTO{Code: int(e.Code), Name: e.Name}
	}
	return out
}

// EquipmentSlots are the twenty worn-area slots of character_inventory (the codes the
// equipment answer prints in slot/slotName).
func (s *Service) EquipmentSlots() []EntryDTO {
	entries := catalog.EquipmentSlots()
	out := make([]EntryDTO, len(entries))
	for i, e := range entries {
		out[i] = EntryDTO{Code: int(e.Code), Name: e.Name}
	}
	return out
}

// InventoryTypes are the twenty-nine INVTYPE_* codes of item_template.InventoryType.
func (s *Service) InventoryTypes() []EntryDTO {
	entries := catalog.InventoryTypes()
	out := make([]EntryDTO, len(entries))
	for i, e := range entries {
		out[i] = EntryDTO{Code: int(e.Code), Name: e.Name}
	}
	return out
}
