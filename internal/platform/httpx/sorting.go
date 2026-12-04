package httpx

import (
	"fmt"
	"net/url"
	"strings"
)

// Sort directions of a list request.
const (
	OrderAsc  = "asc"
	OrderDesc = "desc"
)

// ParseSortField resolves ?sort= against the allowlist the feature package passes.
// Unknown fields and unknown values are errors: filtering and sorting only ever run
// on columns the feature listed (AGENTS.md), never on a client-chosen name.
func ParseSortField(q url.Values, def string, allowed ...string) (string, error) {
	raw := q.Get("sort")
	if raw == "" {
		return def, nil
	}
	for _, a := range allowed {
		if a == raw {
			return raw, nil
		}
	}
	return "", fmt.Errorf("параметр sort должен быть одним из: %s", strings.Join(allowed, ", "))
}

// ParseOrder resolves ?order= (asc|desc, default asc).
func ParseOrder(q url.Values) (string, error) {
	raw := q.Get("order")
	switch raw {
	case "", OrderAsc:
		return OrderAsc, nil
	case OrderDesc:
		return OrderDesc, nil
	default:
		return "", fmt.Errorf("параметр order должен быть asc или desc, получено %q", raw)
	}
}
