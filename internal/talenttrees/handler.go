package talenttrees

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Path is the route of the talent tree catalog. It sits under /catalog like the
// dictionary routes, although the data comes from the database - and the /catalog
// prefix is already in the public allowlist (cmd/api/app.go, publicRoutes), so the
// front can draw a talent calculator before anyone logs in.
const Path = "/api/v1/catalog/talent-trees"

// Handler adapts the HTTP layer to the service. defaultLocale comes from the
// config (API_DEFAULT_LOCALE) and only matters for requests without ?locale=.
// The locale selects the aowow loc column of the texts and is echoed in meta;
// the reference carries no translations on this server, so every locale answers
// the enUS text today (discovery/endpoint/api/v1/locales/).
type Handler struct {
	service       *Service
	defaultLocale string
	logger        *slog.Logger
}

func NewHandler(service *Service, defaultLocale string, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, defaultLocale: defaultLocale, logger: logger}
}

// Register mounts the feature's route on the engine.
func (h *Handler) Register(r gin.IRouter) {
	r.GET(Path, h.list)
}

func (h *Handler) list(c *gin.Context) {
	q := c.Request.URL.Query()
	locale, err := httpx.ParseLocale(q, h.defaultLocale)
	if err != nil {
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}
	class, err := ParseClassFilter(q)
	if err != nil {
		// The parse error names the parameter and the accepted range, like the
		// filters of the character list; an unknown parameter stays ignored.
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}

	trees, err := h.service.List(c.Request.Context(), class, locale)
	if err != nil {
		// The database error goes to the log only, the client learns the
		// catalog is temporarily unavailable.
		h.logger.Error("справочник деревьев талантов", slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "The talent tree catalog is unavailable, try again later")
		return
	}

	httpx.OK(c, http.StatusOK, trees, Meta{Total: len(trees), Locale: locale})
}
