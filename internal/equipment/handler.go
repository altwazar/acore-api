package equipment

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// basePath is where the equipment routes hang off the characters routes; the routes
// themselves are {basePath}/{id}/equipment and {basePath}/by-name/{name}/equipment,
// sharing the path parameters of the card routes (discovery README, "The response and its sources").
const basePath = "/api/v1/characters"

// PathByID and PathByName are the mounted routes, exported for the contract check.
const (
	PathByID   = basePath + "/:id/equipment"
	PathByName = basePath + "/by-name/:name/equipment"
)

// Handler adapts the HTTP layer to the service. defaultLocale comes from the config
// (API_DEFAULT_LOCALE) and only matters for requests without ?locale= - here the
// locale does select the item names, through item_template_locale.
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

// Register mounts the feature's routes on the engine. gin keeps the static "by-name"
// branch and the ":id" wildcard as siblings, and the path parameter names match the
// card routes, so /characters/2507/equipment and /characters/by-name/Keles/equipment
// live beside the cards without a routing conflict.
func (h *Handler) Register(r gin.IRouter) {
	r.GET(PathByID, h.byID)
	r.GET(PathByName, h.byName)
}

func (h *Handler) byID(c *gin.Context) {
	id, err := ParsePathID(c.Param("id"))
	if err != nil {
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data, found, err := h.service.GetByID(c.Request.Context(), id, locale)
	h.write(c, "character equipment", fmt.Sprintf("id=%d", id),
		fmt.Sprintf("Character with id %d not found", id), data, found, err, locale)
}

func (h *Handler) byName(c *gin.Context) {
	name, err := ParsePathName(c.Param("name"))
	if err != nil {
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data, found, err := h.service.GetByName(c.Request.Context(), name, locale)
	h.write(c, "character equipment by name", fmt.Sprintf("name=%s", name),
		fmt.Sprintf("Character named %s not found", name), data, found, err, locale)
}

// parseLocale validates ?locale= like every other endpoint does; the answer selects
// the row of item_template_locale for the item names.
func (h *Handler) parseLocale(c *gin.Context) (string, bool) {
	locale, err := httpx.ParseLocale(c.Request.URL.Query(), h.defaultLocale)
	if err != nil {
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return "", false
	}
	return locale, true
}

// write is the answer of both routes: 500 when the database failed, 404 when there is
// no such character, the object when there is. meta echoes the locale, the item list
// itself is never paginated (at most twenty worn slots).
func (h *Handler) write(c *gin.Context, logWhat, subject, notFound string, data *Response, found bool, err error, locale string) {
	if err != nil {
		// The database error goes to the log only; the client learns that the
		// equipment is temporarily unavailable, nothing about the query or the schema.
		h.logger.Error(logWhat, slog.String("query", subject), slog.Any("error", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "The character equipment is unavailable, try again later")
		return
	}
	if !found {
		// The absence of a character is not a server fault: the access log
		// already records the 404.
		httpx.AbortProblem(c, http.StatusNotFound, "", notFound)
		return
	}
	httpx.OK(c, http.StatusOK, data, Meta{Locale: locale})
}
