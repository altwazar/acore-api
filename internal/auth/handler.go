package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// The routes of the feature. TokenPath is the one route of the API a client may call
// without a token - it is what obtains one; MePath demands one.
const (
	TokenPath = "/api/v1/auth/token"
	MePath    = "/api/v1/auth/me"
)

// loginBodyLimit bounds the request body of the login route. The route is reachable without
// a token, so an unauthenticated client must not be able to make the process read a large
// body: the two fields of the answer are short, and the game's own limits are 32 characters
// for a name and 16 for a password.
const loginBodyLimit = 4096

// Handler adapts the HTTP layer to the service.
type Handler struct {
	service *Service
	limiter *LoginLimiter
	logger  *slog.Logger
}

// NewHandler builds the handler. A nil limiter means "no throttle", which only the tests use:
// the wiring always passes one (API_AUTH_LOGIN_RATE).
func NewHandler(service *Service, limiter *LoginLimiter, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, limiter: limiter, logger: logger}
}

// Register mounts the two routes on the engine.
func (h *Handler) Register(r gin.IRouter) {
	r.POST(TokenPath, h.token)
	r.GET(MePath, h.me)
}

// loginRequest is the body of POST /api/v1/auth/token.
type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) token(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, loginBodyLimit)

	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// The decoder's own text names Go types and JSON paths; the client gets the shape
		// it should have sent instead.
		httpx.AbortProblem(c, http.StatusBadRequest, "", `a JSON body shaped {"username": "...", "password": "..."}`)
		return
	}

	// The trim cuts what the client typed around the name. A row whose stored name has a
	// trailing space stays unreachable: that is the column's collation business, not this
	// code's.
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		httpx.AbortProblem(c, http.StatusBadRequest, "", "Both username and password are required")
		return
	}
	// account.username is varchar(32); a longer name cannot exist, and refusing it here
	// keeps a scanner from feeding long strings into the hash.
	if len(req.Username) > 32 {
		httpx.AbortProblem(c, http.StatusBadRequest, "", "An account name is at most 32 characters")
		return
	}

	address := c.ClientIP()
	if h.limiter != nil {
		retryAfter, ok, err := h.limiter.Allow(c.Request.Context(), address, req.Username)
		if err != nil {
			// A counter that cannot be read must not lock the API out of its own login
			// route; the attempt goes through and the fault goes to the log.
			h.logger.Error("счётчик попыток входа", slog.Any("ошибка", err))
		} else if !ok {
			h.logger.Warn("превышена норма попыток входа",
				slog.String("username", req.Username),
				slog.String("addr", address),
				slog.Duration("retryAfter", retryAfter),
			)
			httpx.AbortTooManyRequests(c, retryAfter, "Too many sign-in attempts, try again later")
			return
		}
	}

	result, err := h.service.Login(c.Request.Context(), req.Username, req.Password, address)
	if err != nil {
		h.writeLoginError(c, req.Username, address, err)
		return
	}

	if h.limiter != nil {
		if err := h.limiter.Passed(c.Request.Context(), address, req.Username); err != nil {
			h.logger.Error("сброс счётчика попыток входа", slog.Any("ошибка", err))
		}
	}

	// The token is a credential: it goes to the client, never to the log.
	h.logger.Info("вход",
		slog.Uint64("accountId", uint64(result.Account.ID)),
		slog.String("username", result.Account.Username),
		slog.Uint64("gmlevel", uint64(result.Account.GMLevel)),
		slog.String("addr", address),
	)
	httpx.OK(c, http.StatusOK, toTokenCard(result.Token, result.Account), nil)
}

// loginChallenge is the WWW-Authenticate of this route's 401. RFC 7235 asks a 401 to name how
// to authenticate, and here the credential is the game account's name and password, not a
// token: the token challenge of the other routes would ask for a header this route never reads.
const loginChallenge = `Bearer error="invalid_request", error_description="the username and password of a game account are required"`

// writeLoginError maps the service's refusals to the contract: 401 for anything that says
// "these credentials are not yours" (one answer for an unknown name and a wrong password),
// 403 for an account or address that is not allowed in, 500 for the database.
func (h *Handler) writeLoginError(c *gin.Context, username, address string, err error) {
	switch {
	case errors.Is(err, ErrBadCredentials):
		// Not a warning: a wrong password is the normal case of a public route, and a log
		// line per attempt is what a scanner wants.
		h.logger.Info("отказано в токене",
			slog.String("username", username),
			slog.String("addr", address),
			slog.String("reason", "credentials"),
		)
		httpx.AbortUnauthorizedWithChallenge(c, loginChallenge, ErrBadCredentials.Error())
	case errors.Is(err, ErrAccountLocked), errors.Is(err, ErrAccountBanned),
		errors.Is(err, ErrIPBanned), errors.Is(err, ErrBotAccount):
		h.logger.Warn("отказано в токене",
			slog.String("username", username),
			slog.String("addr", address),
			slog.String("reason", err.Error()),
		)
		httpx.AbortProblem(c, http.StatusForbidden, "", err.Error())
	default:
		h.logger.Error("вход", slog.String("username", username), slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "Sign-in is unavailable, try again later")
	}
}

// me answers GET /api/v1/auth/me: the account the bearer token names, read from the database
// again so that a changed security level or locale shows up immediately.
func (h *Handler) me(c *gin.Context) {
	claims, ok := Current(c)
	if !ok {
		// Unreachable behind RequireAuth; stated anyway so that a route mounted without the
		// middleware cannot answer with a half-built card.
		httpx.AbortUnauthorized(c, noTokenDetail)
		return
	}

	accountID, err := claims.AccountID()
	if err != nil {
		// Unreachable behind RequireAuth, which reads the subject the same way; stated
		// anyway. The internal wording of the claim stays in the log, the client gets the
		// answer it gets for any token this API did not issue.
		h.logger.Warn("токен без идентификатора аккаунта", slog.Any("ошибка", err))
		httpx.AbortInvalidToken(c, badTokenDetail)
		return
	}

	account, err := h.service.Me(c.Request.Context(), accountID)
	if err != nil {
		if errors.Is(err, ErrAccountGone) {
			// The token is still correctly signed, but its subject is gone: the only answer
			// that is not a lie is a new login.
			httpx.AbortInvalidToken(c, err.Error())
			return
		}
		h.logger.Error("карточка аккаунта", slog.Uint64("accountId", uint64(accountID)), slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "The account card is unavailable, try again later")
		return
	}

	httpx.OK(c, http.StatusOK, toAccountCard(*account), nil)
}
