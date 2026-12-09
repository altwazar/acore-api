package catalog

// Locales is the allowlist of supported ?locale= values. The list is the localized
// tables the acore_* schemas actually ship (*_locale tables, counted in
// discovery/endpoint/api/v1/characters/08-dictionaries.sql); enUS is not a locale table but
// the base columns, so it is always valid and the default.
var Locales = []string{"enUS", "deDE", "esES", "esMX", "frFR", "koKR", "ruRU", "zhCN", "zhTW"}

// IsLocale reports whether the value is on the allowlist.
func IsLocale(locale string) bool {
	for _, l := range Locales {
		if l == locale {
			return true
		}
	}
	return false
}

// AowowLocIndex maps a locale to the 1-based position of its column inside the fixed
// aowow loc list used by ELT() in the queries:
// name_loc0, name_loc2, name_loc3, name_loc4, name_loc6, name_loc8.
// The aowow reference localizes only its site languages, and the column numbering is
// the aowow one: loc2 = frFR, loc3 = deDE, loc4 = zhCN, loc6 = esES, loc8 = ruRU
// (measured on the research database, discovery/endpoint/api/v1/locales/). koKR, esMX
// and zhTW have no column at all and map to 1 (loc0) - the same answer as the loc0
// fallback the queries apply to every empty or missing localized cell. On this server
// the loc columns of every aowow table the endpoints read are empty or copies of
// loc0, so the selection currently always lands on the enUS text; the mechanism is
// in place for the day the translations arrive.
func AowowLocIndex(locale string) int32 {
	switch locale {
	case "frFR":
		return 2
	case "deDE":
		return 3
	case "zhCN":
		return 4
	case "esES":
		return 5
	case "ruRU":
		return 6
	default: // enUS and the three languages aowow does not ship
		return 1
	}
}
