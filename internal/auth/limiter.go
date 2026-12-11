package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ulule/limiter/v3"
	memstore "github.com/ulule/limiter/v3/drivers/store/memory"
)

// LoginLimiter slows down a search for passwords.
//
// The server's own defense does not apply to this API: acore_auth.failed_logins and the
// auto-lock are written by the authserver, and the database user of the API has SELECT only
// (discovery/endpoint/api/v1/auth/README.md), so the API may not touch them. The check itself is also cheap -
// one SHA1 pair and one modular exponentiation, well under a millisecond - and the game
// client caps a password at 16 characters (MAX_PASS_STR), which is a small space to search.
// Without a throttle of its own the endpoint would be a password oracle.
//
// There are two counters, because the two ways to search differ: many passwords for one
// account name (the account counter stops it) and one password tried against many account
// names (the address counter stops it).
//
// The counters live in the memory of this process. A second API process counts its own
// attempts; with more than one instance behind a load balancer the store has to be shared
// (limiter ships a redis driver for exactly that) - noted as a limit, not solved here.
type LoginLimiter struct {
	byAddress *limiter.Limiter
	byAccount *limiter.Limiter
}

// NewLoginLimiter builds the throttle from a rate in limiter's short form, "<limit>-<period>":
// "10-M" is ten attempts per minute. The same rate is used for both counters.
func NewLoginLimiter(rate string) (*LoginLimiter, error) {
	parsed, err := limiter.NewRateFromFormatted(rate)
	if err != nil {
		return nil, fmt.Errorf(`login rate %q: expected the "limit-period" format, for example 10-M (S, M, H or D)`, rate)
	}
	// One store, two counter families: the key prefixes keep them apart.
	store := memstore.NewStore()
	return &LoginLimiter{
		byAddress: limiter.New(store, parsed),
		byAccount: limiter.New(store, parsed),
	}, nil
}

// Allow counts one login attempt for this address and this account name and reports whether
// the attempt may run at all. When it may not, the duration says how long is left in the
// window - the handler puts it into Retry-After.
//
// The account key is the name upper-cased the way the server upper-cases names, so "testuser"
// and "TESTUSER" spend the same counter and a case-changing search does not buy extra tries.
func (l *LoginLimiter) Allow(ctx context.Context, address, username string) (retryAfter time.Duration, ok bool, err error) {
	ipCtx, err := l.byAddress.Increment(ctx, "ip:"+keyOrUnknown(address), 1)
	if err != nil {
		return 0, true, err
	}
	accCtx, err := l.byAccount.Increment(ctx, "account:"+accountKey(username), 1)
	if err != nil {
		return 0, true, err
	}

	if !ipCtx.Reached && !accCtx.Reached {
		return 0, true, nil
	}
	return longestReset(ipCtx, accCtx), false, nil
}

// Passed reports a successful login: the counters of this address and account name start over,
// so a user who mistyped a password twice is not punished on the next visit. A search that
// never succeeds never reaches this call, so its counters keep filling.
func (l *LoginLimiter) Passed(ctx context.Context, address, username string) error {
	if _, err := l.byAddress.Reset(ctx, "ip:"+keyOrUnknown(address)); err != nil {
		return err
	}
	if _, err := l.byAccount.Reset(ctx, "account:"+accountKey(username)); err != nil {
		return err
	}
	return nil
}

// accountKey normalizes the name for the counter. An empty name still gets a key: attempts
// against no name at all are counted too, they are what a scanner does before it knows any
// valid name.
func accountKey(username string) string {
	name := Utf8ToUpperOnlyLatin(strings.TrimSpace(username))
	if name == "" {
		return "<empty>"
	}
	return name
}

func keyOrUnknown(key string) string {
	if key == "" {
		return "<unknown>"
	}
	return key
}

// longestReset is the wait the client has to observe: the later of the two windows. Reset is
// the unix second at which the window opens again.
func longestReset(counters ...limiter.Context) time.Duration {
	var best time.Duration
	for _, c := range counters {
		wait := time.Until(time.Unix(c.Reset, 0))
		if wait > best {
			best = wait
		}
	}
	if best < 0 {
		return 0
	}
	return best
}
