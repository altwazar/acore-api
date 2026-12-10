package auth

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	gendb "github.com/altwazar/acore-api/db/gen/auth"
)

// Account is the state of one acore_auth account: the columns the API shows and the ones
// that decide whether a token may be issued at all. Password material is deliberately not
// here (see SecretAccount), and neither is session_key, totp_secret, e-mail or last_ip:
// the first two are empty on the research server, the rest is personal data the API has no
// reason to publish (discovery/endpoint/api/v1/auth/README.md).
type Account struct {
	ID        uint32
	Username  string
	Locked    bool
	IsBot     bool
	GMLevel   uint8
	Locale    string
	Expansion uint8

	// JoinEpoch and LastLoginEpoch are unix counters (the queries read UNIX_TIMESTAMP, so
	// the server's session time zone cannot shift them); 0 means "unknown" and the DTO
	// omits the field. TimePlayed is account.totaltime in seconds as the server counts it.
	JoinEpoch      int64
	LastLoginEpoch int64
	TimePlayed     uint32
}

// SecretAccount is the row the login check needs: the account state plus its SRP6 pair.
// The salt and the verifier never leave the package - the service passes them to
// PasswordMatches and drops them, no DTO, log line or error message carries them.
type SecretAccount struct {
	Account
	Salt     []byte
	Verifier []byte
}

// Repository is the read side of acore_auth (db/queries/auth/auth.sql). Everything is a
// SELECT: the database user of the API has SELECT only, so a failed login cannot raise
// account.failed_logins and a ban cannot be written here (discovery/endpoint/api/v1/auth/README.md).
type Repository interface {
	// AccountByName looks the login row up by name. account.username is
	// utf8mb4_unicode_ci, so the match ignores case; the spelling that comes back is the
	// one the password hash was built over.
	AccountByName(ctx context.Context, username string, realmID int32) (*SecretAccount, bool, error)

	// AccountByID reads the current state of the account a token names, without password
	// material.
	AccountByID(ctx context.Context, id uint32, realmID int32) (*Account, bool, error)

	// AccountBanned and IPBanned report whether a ban covers the account or the client
	// address right now. No ban row at all means not banned.
	AccountBanned(ctx context.Context, id uint32) (bool, error)
	IPBanned(ctx context.Context, ip string) (bool, error)
}

// sqlcRepository implements Repository with the queries generated from
// db/queries/auth/auth.sql.
type sqlcRepository struct{ q *gendb.Queries }

func NewSQLCRepository(q *gendb.Queries) Repository { return &sqlcRepository{q: q} }

func (r *sqlcRepository) AccountByName(ctx context.Context, username string, realmID int32) (*SecretAccount, bool, error) {
	row, err := r.q.AuthAccountByName(ctx, gendb.AuthAccountByNameParams{
		RealmID:  realmID,
		Username: username,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &SecretAccount{
		Account: Account{
			ID:        row.ID,
			Username:  row.Username,
			Locked:    row.Locked != 0,
			IsBot:     boolFromExpr(row.IsBot),
			GMLevel:   gmlevelFromExpr(row.Gmlevel),
			Locale:    row.Locale,
			Expansion: row.Expansion,
		},
		Salt:     row.Salt,
		Verifier: row.Verifier,
	}, true, nil
}

func (r *sqlcRepository) AccountByID(ctx context.Context, id uint32, realmID int32) (*Account, bool, error) {
	row, err := r.q.AuthAccountByID(ctx, gendb.AuthAccountByIDParams{RealmID: realmID, ID: id})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &Account{
		ID:             row.ID,
		Username:       row.Username,
		Locked:         row.Locked != 0,
		IsBot:          boolFromExpr(row.IsBot),
		GMLevel:        gmlevelFromExpr(row.Gmlevel),
		Locale:         row.Locale,
		Expansion:      row.Expansion,
		JoinEpoch:      row.Joindate,
		LastLoginEpoch: int64FromExpr(row.LastLogin),
		TimePlayed:     row.Totaltime,
	}, true, nil
}

func (r *sqlcRepository) AccountBanned(ctx context.Context, id uint32) (bool, error) {
	banned, err := r.q.AuthAccountBan(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return banned.Valid && banned.Bool, nil
}

func (r *sqlcRepository) IPBanned(ctx context.Context, ip string) (bool, error) {
	banned, err := r.q.AuthIPBan(ctx, ip)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return banned.Valid && banned.Bool, nil
}

// boolFromExpr reads the (a.username LIKE 'rndbot%') expression. sqlc types a computed
// column as interface{}; the driver answers a MySQL boolean expression with int64 0/1, the
// other cases keep the converter honest about what the driver could send instead (the same
// helper the character repository uses).
func boolFromExpr(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case int32:
		return x != 0
	case int:
		return x != 0
	case uint64:
		return x != 0
	case []byte:
		return len(x) > 0 && x[0] != '0'
	case string:
		return x != "" && x != "0"
	default:
		return false
	}
}

// gmlevelFromExpr reads COALESCE(MAX(aa.gmlevel), 0). The column is tinyint unsigned, so a
// level outside 0-4 would mean a hand-edited row: the value is kept as it is, the service
// does not invent a cap, and the answer carries the code with no name for it (the catalog
// dictionary covers 0-4).
func gmlevelFromExpr(v any) uint8 {
	switch x := v.(type) {
	case nil:
		return 0
	case int64:
		return uint8(x)
	case int32:
		return uint8(x)
	case int:
		return uint8(x)
	case uint64:
		return uint8(x)
	case uint8:
		return x
	case []byte:
		return uint8FromBytes(x)
	case string:
		return uint8FromBytes([]byte(x))
	default:
		return 0
	}
}

// int64FromExpr reads COALESCE(UNIX_TIMESTAMP(last_login), 0): the driver sends the integer
// or NULL (a column the generator could not type), 0 means "never logged in".
func int64FromExpr(v any) int64 {
	switch x := v.(type) {
	case nil:
		return 0
	case int64:
		return x
	case int32:
		return int64(x)
	case int:
		return int64(x)
	case uint64:
		return int64(x)
	case []byte:
		return int64FromBytes(x)
	case string:
		return int64FromBytes([]byte(x))
	default:
		return 0
	}
}

// uint8FromBytes and int64FromBytes cover the textual form a driver may send for a numeric
// expression. A value that does not parse is 0, which is already the meaning of "the
// account has no account_access row".
func uint8FromBytes(b []byte) uint8 {
	n, err := strconv.ParseUint(string(b), 10, 8)
	if err != nil {
		return 0
	}
	return uint8(n)
}

func int64FromBytes(b []byte) int64 {
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
