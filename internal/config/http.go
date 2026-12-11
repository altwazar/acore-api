package config

import (
	"fmt"
	"net/netip"
	"os"
	"strings"
)

// EnvTrustedProxies names the addresses whose X-Forwarded-For header may be believed
// (and the corresponding .env key). Empty means "trust none": the address of the direct
// connection is the client address, which is the safe default when the API is reachable
// directly.
const EnvTrustedProxies = "API_TRUSTED_PROXIES"

// DefaultTrustedProxies trusts no proxy, so a client cannot name its own address.
const DefaultTrustedProxies = ""

// proxiesFromEnv reads the proxy list: addresses or CIDR blocks separated by commas,
// spaces or newlines. The values are handed to gin's SetTrustedProxies, which reads them as
// CIDR blocks and accepts a bare address as a single one.
func proxiesFromEnv() ([]string, []string) {
	var problems []string

	v, ok := os.LookupEnv(EnvTrustedProxies)
	if !ok {
		v = DefaultTrustedProxies
	}

	var proxies []string
	for _, item := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' || r == '\t' }) {
		if err := validateProxy(item); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvTrustedProxies, item, err))
			continue
		}
		proxies = append(proxies, item)
	}
	return proxies, problems
}

// validateProxy accepts an IP address or a CIDR block. A hostname is refused: gin resolves
// nothing here, and a name in this list would silently do nothing.
func validateProxy(v string) error {
	if _, err := netip.ParsePrefix(v); err == nil {
		return nil
	}
	if _, err := netip.ParseAddr(v); err == nil {
		return nil
	}
	return fmt.Errorf("expected an IP (192.0.2.1) or a network (192.0.2.0/24), host names are not accepted")
}
