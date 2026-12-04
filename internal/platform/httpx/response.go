package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// OK writes the success envelope of the API: {"data": ..., "meta": ...} (AGENTS.md).
// A nil meta is omitted, so single-object answers stay {"data": ...}.
func OK(c *gin.Context, status int, data any, meta any) {
	if status == 0 {
		status = http.StatusOK
	}
	body := gin.H{"data": data}
	if meta != nil {
		body["meta"] = meta
	}
	c.JSON(status, body)
}

// ListMeta is the meta block of every list response: the pagination echo, the total
// size of the filtered selection, the locale the answer was built for and the
// effective sorting. Fields are lowerCamelCase as the whole contract (AGENTS.md).
type ListMeta struct {
	Page    int    `json:"page"`
	PerPage int    `json:"perPage"`
	Total   int64  `json:"total"`
	Locale  string `json:"locale"`
	Sort    string `json:"sort"`
	Order   string `json:"order"`
}
