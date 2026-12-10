package guilds

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Path is the route of the guild directory. It sits under /catalog like the
// dictionary routes, although the data comes from the database.
const Path = "/api/v1/catalog/guilds"

// Handler adapts the HTTP layer to the service. defaultLocale comes from the
// config (API_DEFAULT_LOCALE) and only matters for requests without ?locale=.
// Guild names are not localized in any table, so the parameter is validated and
// echoed, exactly like in the character list and the dictionaries.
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

// Register mounts the feature's routes on the engine.
func (h *Handler) Register(r gin.IRouter) {
	r.GET(Path, h.list)
}

func (h *Handler) list(c *gin.Context) {
	locale, err := httpx.ParseLocale(c.Request.URL.Query(), h.defaultLocale)
	if err != nil {
		// The parse errors are written for the client: the sentence of
		// ParseLocale names the parameter and the accepted values.
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}

	entries, err := h.service.List(c.Request.Context())
	if err != nil {
		// Unlike the catalogapi dictionaries this endpoint reads the database, so
		// it can fail like the character list does: the database error goes to the
		// log only, the client learns the directory is temporarily unavailable.
		h.logger.Error("справочник гильдий", slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "The guild directory is unavailable, try again later")
		return
	}

	httpx.OK(c, http.StatusOK, entries, Meta{Total: len(entries), Locale: locale})
}
