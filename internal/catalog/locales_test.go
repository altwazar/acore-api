package catalog

import "testing"

// AowowLocIndex is the position inside the fixed ELT list
// name_loc0, name_loc2, name_loc3, name_loc4, name_loc6, name_loc8 - the aowow
// column numbering measured in discovery/endpoint/api/v1/locales/. The three
// languages aowow does not ship must land on loc0, like the fallback rule.
func TestAowowLocIndex(t *testing.T) {
	want := map[string]int32{
		"enUS": 1,
		"frFR": 2,
		"deDE": 3,
		"zhCN": 4,
		"esES": 5,
		"ruRU": 6,
		"koKR": 1,
		"esMX": 1,
		"zhTW": 1,
		"":     1,
		"xxYY": 1,
	}
	for locale, index := range want {
		if got := AowowLocIndex(locale); got != index {
			t.Errorf("AowowLocIndex(%q) = %d, want %d", locale, got, index)
		}
	}
	for _, locale := range Locales {
		if i := AowowLocIndex(locale); i < 1 || i > 6 {
			t.Errorf("AowowLocIndex(%q) = %d outside the ELT list", locale, i)
		}
	}
}
