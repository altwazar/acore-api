package httpx

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ProblemContentType is the media type of an error body as of RFC 9457.
const ProblemContentType = "application/problem+json"

// Problem is an error body as of RFC 9457: machine readable fields only, no stack traces
// and no internal details. Detail is meant for a human and stays in the client's locale.
type Problem struct {
	// Type is a URI that identifies the error class. Most errors are fine with the
	// default "about:blank"; a stable identifier is set when the frontend has to react
	// to a specific class.
	Type string `json:"type"`
	// Title is a short, stable summary of the error class, e.g. "Not Found".
	Title string `json:"title"`
	// Status repeats the HTTP status code.
	Status int `json:"status"`
	// Detail explains what went wrong in this particular request.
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
