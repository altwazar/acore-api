package catalogapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Routes of the reference dictionaries.
const (
	PathRaces          = "/api/v1/catalog/races"
	PathClasses        = "/api/v1/catalog/classes"
	PathGenders        = "/api/v1/catalog/genders"
	PathEquipmentSlots = "/api/v1/catalog/equipment-slots"
	PathInventoryTypes = "/api/v1/catalog/inventory-types"
)

// Handler answers the catalog routes. defaultLocale comes from the config
// (API_DEFAULT_LOCALE) and only matters for requests without ?locale=. There is no
// logger: the data is static, so beyond a rejected locale nothing can fail.
type Handler struct {
	service       *Service
	defaultLocale string
}

func NewHandler(service *Service, defaultLocale string) *Handler {
	return &Handler{service: service, defaultLocale: defaultLocale}
}

// Register mounts the feature's routes on the engine.
func (h *Handler) Register(r gin.IRouter) {
	r.GET(PathRaces, h.races)
	r.GET(PathClasses, h.classes)
	r.GET(PathGenders, h.genders)
	r.GET(PathEquipmentSlots, h.equipmentSlots)
	r.GET(PathInventoryTypes, h.inventoryTypes)
}

// parseLocale validates ?locale= like every other endpoint does; the answer is a
// dictionary key regardless of the locale and is only echoed in meta.
func (h *Handler) parseLocale(c *gin.Context) (string, bool) {
	locale, err := httpx.ParseLocale(c.Request.URL.Query(), h.defaultLocale)
	if err != nil {
		// Same as in the character handler: the parse errors are written for the
		// client, an English sentence naming the parameter and the accepted values.
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return "", false
	}
	return locale, true
}

func (h *Handler) races(c *gin.Context) {
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data := h.service.Races()
	httpx.OK(c, http.StatusOK, data, Meta{Total: len(data), Locale: locale})
}

func (h *Handler) classes(c *gin.Context) {
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data := h.service.Classes()
	httpx.OK(c, http.StatusOK, data, Meta{Total: len(data), Locale: locale})
}

func (h *Handler) genders(c *gin.Context) {
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data := h.service.Genders()
	httpx.OK(c, http.StatusOK, data, Meta{Total: len(data), Locale: locale})
}

func (h *Handler) equipmentSlots(c *gin.Context) {
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data := h.service.EquipmentSlots()
	httpx.OK(c, http.StatusOK, data, Meta{Total: len(data), Locale: locale})
}

func (h *Handler) inventoryTypes(c *gin.Context) {
	locale, ok := h.parseLocale(c)
	if !ok {
		return
	}
	data := h.service.InventoryTypes()
	httpx.OK(c, http.StatusOK, data, Meta{Total: len(data), Locale: locale})
}
