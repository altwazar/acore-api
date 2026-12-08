package httpx

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// problemRouter answers /missing through AbortProblem and has a second handler after it,
// so the test can see that the chain really stops.
func problemRouter(status int, title, detail string) *gin.Engine {
	r := NewRouter(Options{Logger: quietLogger()})
	r.GET("/missing",
		func(c *gin.Context) { AbortProblem(c, status, title, detail) },
		func(c *gin.Context) { c.String(http.StatusTeapot, "handler after AbortProblem") },
	)
	return r
}

func TestProblemBodyIsRFC9457(t *testing.T) {
	w := get(problemRouter(http.StatusNotFound, "", "Character with id 42 not found"), "/missing")

	require.Equal(t, http.StatusNotFound, w.Code)
	require.Equal(t, ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

	var body Problem
	require.NoError(t, decodeJSON(w, &body))
	require.Equal(t, "about:blank", body.Type)
	require.Equal(t, "Not Found", body.Title, "the title falls back to the status text")
	require.Equal(t, http.StatusNotFound, body.Status)
	require.Equal(t, "Character with id 42 not found", body.Detail)
	require.Equal(t, "/missing", body.Instance)
}

func TestProblemStopsTheChain(t *testing.T) {
	w := get(problemRouter(http.StatusBadRequest, "Bad Request", "bad parameter"), "/missing")

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.NotContains(t, w.Body.String(), "handler after AbortProblem")

	var body Problem
	require.NoError(t, decodeJSON(w, &body))
	require.Equal(t, "Bad Request", body.Title)
}

// The challenge is a header the client parses: like detail, it never carries the operator's
// language (the code rules in AGENTS.md split output by its reader).
func TestChallengesCarryNoOperatorLanguage(t *testing.T) {
	for _, challenge := range []string{UnauthorizedChallenge, InvalidTokenChallenge} {
		require.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", challenge, "WWW-Authenticate: %s", challenge)
	}
}

func TestProblemOmitsEmptyFields(t *testing.T) {
	w := get(problemRouter(http.StatusInternalServerError, "", ""), "/missing")

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotContains(t, w.Body.String(), "detail")
	require.NotContains(t, w.Body.String(), "null")
}
