package auth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The limiter is the only defense this endpoint has: the game writes failed_logins and locks
// accounts itself, and the database user of the API may not write anything
// (discovery/endpoint/api/v1/auth/README.md). What these tests pin down is the counter model -
// one counter per address, one per account name, both spending the same window - and that a
// successful login clears the counters of that client.
func TestLoginLimiterCountsPerAddressAndPerAccount(t *testing.T) {
	ctx := context.Background()
	limiter, err := NewLoginLimiter("3-M")
	require.NoError(t, err)

	// Three attempts for one address, whatever names they carry: the address counter stops
	// the fourth. This is what a "one password against many names" scan costs the scanner.
	for i := 0; i < 3; i++ {
		retryAfter, ok, err := limiter.Allow(ctx, "198.51.100.20", "NAME"+string(rune('A'+i)))
		require.NoError(t, err)
		assert.Truef(t, ok, "attempt %d of the window", i+1)
		assert.Zero(t, retryAfter)
	}

	retryAfter, ok, err := limiter.Allow(ctx, "198.51.100.20", "NAMEZ")
	require.NoError(t, err)
	assert.False(t, ok, "the fourth attempt from this address")
	assert.Greater(t, retryAfter, time.Duration(0), "Retry-After has to name the rest of the window")
	assert.LessOrEqual(t, retryAfter, time.Minute)

	// Another address is not affected by this one's counter.
	_, ok, err = limiter.Allow(ctx, "198.51.100.21", "TESTUSER")
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestLoginLimiterCountsPerAccountWhateverTheClientTypes(t *testing.T) {
	ctx := context.Background()
	limiter, err := NewLoginLimiter("3-H")
	require.NoError(t, err)

	// Three attempts at one name, spelled differently, and all three fit the window: the
	// counter does not care how the client typed it.
	for _, typed := range []string{"testuser", "TESTUSER", "  TestUser "} {
		_, ok, err := limiter.Allow(ctx, "198.51.100.30", typed)
		require.NoError(t, err)
		assert.Truef(t, ok, "attempt against %q", typed)
	}

	// The fourth attempt at the same name is refused even from another address: that is the
	// "one password against one account, from a pool of addresses" case.
	_, ok, err := limiter.Allow(ctx, "198.51.100.31", "tEsTuSeR")
	require.NoError(t, err)
	assert.False(t, ok)

	// Another name has its own counter; the address of the client does not matter for it.
	_, ok, err = limiter.Allow(ctx, "198.51.100.31", "TESTGM")
	require.NoError(t, err)
	assert.True(t, ok)
}

// An empty name is still an attempt: a scanner counts names before it knows any valid one.
func TestLoginLimiterCountsAnonymousAttempts(t *testing.T) {
	ctx := context.Background()

	for i, empty := range []string{"", "   "} {
		// A fresh limiter per case: the two spellings of "no name at all" share one counter
		// key, and that is worth stating once, not mixed into this check.
		limiter, err := NewLoginLimiter("1-M")
		require.NoError(t, err)

		address := "198.51.100.4" + string(rune('0'+i))
		_, ok, err := limiter.Allow(ctx, address, empty)
		require.NoError(t, err)
		assert.Truef(t, ok, "the first attempt with name %q", empty)

		_, ok, err = limiter.Allow(ctx, address, empty)
		require.NoError(t, err)
		assert.Falsef(t, ok, "the second attempt with name %q", empty)
	}
}

func TestLoginLimiterStartsOverAfterASuccess(t *testing.T) {
	ctx := context.Background()
	limiter, err := NewLoginLimiter("2-M")
	require.NoError(t, err)

	for i := 0; i < 2; i++ {
		_, ok, err := limiter.Allow(ctx, "198.51.100.50", "TESTUSER")
		require.NoError(t, err)
		require.True(t, ok)
	}
	_, ok, err := limiter.Allow(ctx, "198.51.100.50", "TESTUSER")
	require.NoError(t, err)
	require.False(t, ok, "the window is used up")

	require.NoError(t, limiter.Passed(ctx, "198.51.100.50", "testuser"))

	_, ok, err = limiter.Allow(ctx, "198.51.100.50", "TESTUSER")
	require.NoError(t, err)
	assert.True(t, ok, "a user who mistyped a password is not punished afterwards")
}

// An address the server cannot name (a request without a remote address in a test, a proxy
// that swallowed it) still gets one counter, so anonymous clients are throttled together
// rather than for free.
func TestLoginLimiterCountsAddresslessClients(t *testing.T) {
	ctx := context.Background()
	limiter, err := NewLoginLimiter("1-M")
	require.NoError(t, err)

	_, ok, err := limiter.Allow(ctx, "", "TESTUSER")
	require.NoError(t, err)
	require.True(t, ok)

	_, ok, err = limiter.Allow(ctx, "", "TESTGM")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestNewLoginLimiterRejectsARateItCannotCount(t *testing.T) {
	// A limit of 0 is refused by the settings layer, not here (internal/config/auth_test.go
	// covers it): limiter itself parses it.
	for _, rate := range []string{"", "10", "ten-M", "10-X", "-M", "10-M-1"} {
		_, err := NewLoginLimiter(rate)
		assert.Errorf(t, err, "rate %q must be refused", rate)
	}

	for _, rate := range []string{"1-S", "10-M", "100-H", "1000-D", "5-m"} {
		_, err := NewLoginLimiter(rate)
		assert.NoErrorf(t, err, "rate %q must be accepted", rate)
	}
}
