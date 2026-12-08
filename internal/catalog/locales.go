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
