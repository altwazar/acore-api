package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

// The reasons a login attempt is refused. Their text is the answer of the login route: the
// client reads it as the problem detail, so it is English, the language of the contract
// (AGENTS.md), and the log around it keeps its own Russian wording. None of the texts names
// the stored hash, the salt or the ban's author.
//
// ErrBadCredentials is deliberately one error for "there is no such account" and "the
// password is wrong", and the login path spends the same SRP6 work in both cases, so neither
// the answer text nor the timing tells an attacker which accounts exist.
var (
	ErrBadCredentials = errors.New("Invalid username or password")
	ErrAccountLocked  = errors.New("The account is locked")
	ErrAccountBanned  = errors.New("The account is banned by the server administration")
	ErrIPBanned       = errors.New("This address is not allowed to sign in")
	ErrBotAccount     = errors.New("Bot accounts cannot obtain a token")
	ErrAccountGone    = errors.New("The account named in the token no longer exists")
)

// dummySalt and dummyVerifier belong to no account. A login for a name that is not in the
// table is checked against them: the modular exponentiation costs the same milliseconds as a
// real check, so "no such account" and "wrong password" stay indistinguishable in timing too.
var (
	dummySalt     = make([]byte, srpSaltLength)
	dummyVerifier = CalculateVerifier(Utf8ToUpperOnlyLatin("acore-api-none"), "", dummySalt)
)

// LoginResult is what a successful login returns: the token and the account state that was
// copied into it.
type LoginResult struct {
	Token   *Token
	Account Account
}

// Service is the login and account layer of the feature: it reads acore_auth, checks the
// password against the row's SRP6 verifier and issues the token.
//
// realmID is the realm whose access grant counts (API_AUTH_REALM_ID): account_access rows are
// per realm and -1 means every realm, so the queries read `RealmID IN (-1, realmID)`.
type Service struct {
	repo    Repository
	tokens  *Tokens
	realmID int32
	logger  *slog.Logger
}

func NewService(repo Repository, tokens *Tokens, realmID int32, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repo: repo, tokens: tokens, realmID: realmID, logger: logger}
}

// Login checks the credentials of an account and signs a token for it.
//
// The order of the checks is deliberate. The client address is looked at first because a
// banned address must not cost a password check at all. Then the password: the lock, ban and
// bot answers all confirm that an account exists, so they are only given to someone who
// already proved they know its password. That is the same information the game client gets,
// but a caller with a list of names and no passwords learns nothing from it.
//
// clientIP is the address the request came from (gin's ClientIP, i.e. the proxy list decides
// what it means); it is matched against ip_banned.
func (s *Service) Login(ctx context.Context, username, password, clientIP string) (*LoginResult, error) {
	name := strings.TrimSpace(username)
	if name == "" || password == "" {
		return nil, ErrBadCredentials
	}

	banned, err := s.repo.IPBanned(ctx, clientIP)
	if err != nil {
		return nil, err
	}
	if banned {
		return nil, ErrIPBanned
	}

	account, found, err := s.repo.AccountByName(ctx, name, s.realmID)
	if err != nil {
		return nil, err
	}
	if !found {
		PasswordMatches(name, password, dummySalt, dummyVerifier)
		return nil, ErrBadCredentials
	}

	if !PasswordMatches(account.Username, password, account.Salt, account.Verifier) {
		// The username of the row, not the one that was typed: the hash was built over the
		// stored spelling. The name is logged (it is not a secret), the password never is.
		return nil, ErrBadCredentials
	}

	switch {
	case account.Locked:
		return nil, ErrAccountLocked
	case account.IsBot:
		return nil, ErrBotAccount
	}

	banned, err = s.repo.AccountBanned(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if banned {
		return nil, ErrAccountBanned
	}

	token, err := s.tokens.Issue(account.Account, time.Now())
	if err != nil {
		return nil, err
	}
	return &LoginResult{Token: token, Account: account.Account}, nil
}

// Me reads the current state of the account a token names. The row can be gone: an account
// deleted in the game leaves a token that is still signed correctly, and the answer is
// ErrAccountGone rather than a card built from the token's copy.
func (s *Service) Me(ctx context.Context, accountID uint32) (*Account, error) {
	account, found, err := s.repo.AccountByID(ctx, accountID, s.realmID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrAccountGone
	}
	return account, nil
}
