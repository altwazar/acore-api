package characters

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"acore-api/internal/platform/httpx"
)

// Path is the route of the character list.
const Path = "/api/v1/characters"

// Handler adapts the HTTP layer to the service. defaultLocale comes from the config
// (API_DEFAULT_LOCALE) and only matters for requests without ?locale=.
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
	query, err := ParseQuery(c.Request.URL.Query(), h.defaultLocale)
	if err != nil {
		// The parse errors are written for the client: a Russian sentence naming the
		// parameter and the accepted values, safe to show as the problem detail.
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}

	cards, meta, err := h.service.List(c.Request.Context(), query)
	if err != nil {
		// The database error goes to the log only; the client learns that the list
		// is temporarily unavailable, nothing about the query or the schema.
		h.logger.Error("список персонажей", slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "Список персонажей недоступен, попробуйте позже")
		return
	}

	httpx.OK(c, http.StatusOK, cards, meta)
}
