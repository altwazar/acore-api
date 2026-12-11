package httpx

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// ProblemContentType is the media type of an error body as of RFC 9457.
const ProblemContentType = "application/problem+json"

// Problem is an error body as of RFC 9457: machine readable fields only, no stack traces
// and no internal details. Detail is meant for a human and is written in English, the
// language of the API contract (the code rules in AGENTS.md split output by its reader).
type Problem struct {
	// Type is a URI that identifies the error class. Most errors are fine with the
	// default "about:blank"; a stable identifier is set when the frontend has to react
	// to a specific class.
	Type string `json:"type"`
	// Title is a short, stable summary of the error class, e.g. "Not Found".
	Title string `json:"title"`
	// Status repeats the HTTP status code.
	Status int `json:"status"`
	// Detail explains what went wrong in this particular request. It is written in
	// English: the API contract is English, and so is everything else the process prints.
	Detail string `json:"detail,omitempty"`
	// Instance is the request the error belongs to: the request id makes a log entry
	// findable.
	Instance string `json:"instance,omitempty"`
}

// AbortProblem answers with application/problem+json and stops the handler chain. The
// title falls back to the status text, so callers usually pass an empty one.
//
// gin's JSON helper always sends application/json, so the body is marshalled and written
// by hand: that is the only way to get the problem+json media type.
func AbortProblem(c *gin.Context, status int, title, detail string) {
	if title == "" {
		title = http.StatusText(status)
	}

	body, err := json.Marshal(Problem{
		Type:     "about:blank",
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: c.Request.URL.Path,
	})
	if err != nil {
		// Problem holds only strings and an int, so this is unreachable in practice.
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	c.Abort()
	c.Status(status)
	c.Header("Content-Type", ProblemContentType+"; charset=utf-8")
	c.Writer.Write(body)
}

// UnauthorizedChallenge is the WWW-Authenticate value of a 401 that says "this request carried
// no usable token". The scheme is named without a realm: there is one issuer, and the
// parameters tell the client what to do - a token is needed, and only this API can hand one out.
const UnauthorizedChallenge = `Bearer error="invalid_request", error_description="an Authorization: Bearer <token> header is required"`

// InvalidTokenChallenge is the WWW-Authenticate value of a 401 that says "the token you sent is
// not accepted" - expired, foreign, forged. The client's way out is the same (a new login), but
// the parameter is what RFC 7235 defines for this case, and a client that caches a token acts
// on it.
const InvalidTokenChallenge = `Bearer error="invalid_token", error_description="the token was not accepted, obtain a new one"`

// AbortUnauthorized answers 401 in problem+json and names the scheme in WWW-Authenticate, as
// RFC 7235 asks a 401 to do. It is the answer of every route that needs a token, so the
// challenge is written here rather than repeated per feature.
func AbortUnauthorized(c *gin.Context, detail string) {
	AbortUnauthorizedWithChallenge(c, UnauthorizedChallenge, detail)
}

// AbortInvalidToken is the same answer for a token that was sent and refused.
func AbortInvalidToken(c *gin.Context, detail string) {
	AbortUnauthorizedWithChallenge(c, InvalidTokenChallenge, detail)
}

// AbortUnauthorizedWithChallenge answers 401 with a challenge the caller supplies: the login
// route refuses a username and password, and the challenge of a token route would describe the
// wrong credential there.
func AbortUnauthorizedWithChallenge(c *gin.Context, challenge, detail string) {
	c.Header("WWW-Authenticate", challenge)
	AbortProblem(c, http.StatusUnauthorized, "", detail)
}

// AbortTooManyRequests answers 429 with Retry-After in whole seconds. The header is what makes
// the login throttle usable: the throttle counts a window, and a client that knows when the
// window opens does not have to guess.
//
// The seconds are rounded up: 0.4 s truncated to 0 would tell the client to retry at once,
// which is the one thing a 429 should not invite.
func AbortTooManyRequests(c *gin.Context, retryAfter time.Duration, detail string) {
	seconds := int(retryAfter.Seconds())
	if retryAfter > time.Duration(seconds)*time.Second {
		seconds++
	}
	if seconds < 1 {
		seconds = 1
	}
	c.Header("Retry-After", strconv.Itoa(seconds))
	AbortProblem(c, http.StatusTooManyRequests, "", detail)
}
