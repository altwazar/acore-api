package httpx

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/altwazar/acore-api/internal/catalog"
)

// ParseLocale resolves ?locale= against the catalog allowlist, falling back to def
// (the API_DEFAULT_LOCALE setting). The answer itself is only echoed for now - no
// field of the character list needs localized tables - but the parameter is part of
// the contract from the first endpoint.
func ParseLocale(q url.Values, def string) (string, error) {
	raw := q.Get("locale")
	if raw == "" {
		return def, nil
	}
	if !catalog.IsLocale(raw) {
		return "", fmt.Errorf("parameter locale must be one of: %s", strings.Join(catalog.Locales, ", "))
	}
	return raw, nil
}
