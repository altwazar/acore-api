package characters

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/altwazar/acore-api/internal/platform/httpx"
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

// Register mounts the feature's routes on the engine. The two card routes live under
// Path: gin keeps the static "by-name" branch and the ":id" wildcard as siblings, so
// /characters/by-name/Keles answers the name lookup and /characters/2507 the guid one.
// The consequence is that a character called "by-name" could not be read by its name,
// only by its guid - the name rule allows such a name, the roster has no such character,
// and the lookup by guid answers every character anyway.
func (h *Handler) Register(r gin.IRouter) {
	r.GET(Path, h.list)
	r.GET(Path+"/:id", h.detail)
	r.GET(Path+"/by-name/:name", h.byName)
}

func (h *Handler) list(c *gin.Context) {
	query, err := ParseQuery(c.Request.URL.Query(), h.defaultLocale)
	if err != nil {
		// The parse errors are written for the client: an English sentence naming the
		// parameter and the accepted values, safe to show as the problem detail.
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}

	cards, meta, err := h.service.List(c.Request.Context(), query)
	if err != nil {
		// The database error goes to the log only; the client learns that the list
		// is temporarily unavailable, nothing about the query or the schema.
		h.logger.Error("список персонажей", slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "The character list is unavailable, try again later")
		return
	}

	httpx.OK(c, http.StatusOK, cards, meta)
}

// detail answers GET /api/v1/characters/{id}.
func (h *Handler) detail(c *gin.Context) {
	id, err := ParsePathID(c.Param("id"))
	if err != nil {
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}
	card, found, err := h.service.GetByID(c.Request.Context(), id)
	h.writeCard(c, "карточка персонажа", fmt.Sprintf("id=%d", id),
		fmt.Sprintf("Character with id %d not found", id), card, found, err)
}

// byName answers GET /api/v1/characters/by-name/{name}. The name is matched whole and
// case insensitively, so the route finds a character whatever case it was typed in.
func (h *Handler) byName(c *gin.Context) {
	name, err := ParsePathName(c.Param("name"))
	if err != nil {
		httpx.AbortProblem(c, http.StatusBadRequest, "", err.Error())
		return
	}
	card, found, err := h.service.GetByName(c.Request.Context(), name)
	h.writeCard(c, "карточка персонажа по имени", fmt.Sprintf("name=%s", name),
		fmt.Sprintf("Character named %s not found", name), card, found, err)
}

// writeCard is the answer of both card routes: 500 when the database failed, 404 when
// there is no such character, the object when there is. A card is a single object, so
// there is no meta block (httpx.OK omits a nil one) and no locale echo: the card does
// not depend on the locale.
//
// subject is the log's own wording of the request; the client never sees the internal
// error, only the sentence in notFound.
func (h *Handler) writeCard(c *gin.Context, logWhat, subject, notFound string, card *Detail, found bool, err error) {
	if err != nil {
		h.logger.Error(logWhat, slog.String("запрос", subject), slog.Any("ошибка", err))
		httpx.AbortProblem(c, http.StatusInternalServerError, "", "The character card is unavailable, try again later")
		return
	}
	if !found {
		// The absence of a character is not a server fault: the log does not need it,
		// the access log already records the 404.
		httpx.AbortProblem(c, http.StatusNotFound, "", notFound)
		return
	}
	httpx.OK(c, http.StatusOK, card, nil)
}
