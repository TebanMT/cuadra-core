// Package interfaces aloja el wire HTTP del módulo releases:
//
//   - GET  /api/v1/releases/latest/:target/:current_version
//   - GET  /api/v1/releases/version/:target/:version
//   - POST /api/v1/admin/releases                     (shared-secret auth)
//   - POST /api/v1/admin/releases/:version/rollout    (shared-secret auth)
//
// Mantener wire layer separado del use case (igual que el resto del repo)
// nos deja testear los use cases sin Gin y al revés.
package interfaces

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	releasesApp "github.com/cuadra/cuadra-core/src/application/releases"
	"github.com/cuadra/cuadra-core/src/shared/utils"
)

// Controller bundlea los endpoints. AdminToken vacío deshabilita los POST
// admin (devuelven 503) — útil en entornos de desarrollo sin pipeline.
type Controller struct {
	GetLatest       *releasesApp.GetLatest
	GetByVersion    *releasesApp.GetReleaseByVersion
	RegisterRelease *releasesApp.RegisterRelease
	SetRollout      *releasesApp.SetReleaseRollout
	AdminToken      string
}

func NewController(
	get *releasesApp.GetLatest,
	byVersion *releasesApp.GetReleaseByVersion,
	register *releasesApp.RegisterRelease,
	setRollout *releasesApp.SetReleaseRollout,
	adminToken string,
) *Controller {
	return &Controller{
		GetLatest:       get,
		GetByVersion:    byVersion,
		RegisterRelease: register,
		SetRollout:      setRollout,
		AdminToken:      adminToken,
	}
}

func (ctrl *Controller) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1")
	// Public — Tauri updater. Sin auth: la firma ed25519 del payload
	// embebida en el binario es lo que cierra el threat model (ADR-005 §2.1).
	api.GET("/releases/latest/:target/:current_version", ctrl.handleGetLatest)
	// Público — el desktop baja el instalador de SU versión (para poder
	// volver a ella) y verifica la firma con el mismo pubkey embebido.
	api.GET("/releases/version/:target/:version", ctrl.handleGetByVersion)
	// Admin — el pipeline llama acá tras publicar el manifest, y el workflow
	// «Liberar versión» sube el rollout cuando el piloto la valida.
	api.POST("/admin/releases", ctrl.handleRegister)
	api.POST("/admin/releases/:version/rollout", ctrl.handleSetRollout)
}

// channelParam lee ?channel= (default 'stable'). false = inválido (400 ya
// respondido).
func channelParam(c *gin.Context) (string, bool) {
	channel := c.DefaultQuery("channel", "stable")
	if channel != "stable" && channel != "beta" {
		utils.ErrorResponse(c, http.StatusBadRequest, errors.New("channel inválido"))
		return "", false
	}
	return channel, true
}

// authorizeAdmin valida el shared secret del pipeline. false = ya respondió
// 503 (sin token configurado) o 401 (token distinto).
func (ctrl *Controller) authorizeAdmin(c *gin.Context) bool {
	if ctrl.AdminToken == "" {
		utils.ErrorResponse(c, http.StatusServiceUnavailable,
			errors.New("admin releases endpoint deshabilitado (RELEASES_ADMIN_TOKEN no configurado)"))
		return false
	}
	got := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(got), []byte(ctrl.AdminToken)) != 1 {
		utils.ErrorResponse(c, http.StatusUnauthorized, errors.New("token admin inválido"))
		return false
	}
	return true
}

func toManifest(rel *releasesApp.Release) manifestWire {
	return manifestWire{
		Version:   rel.Version,
		Notes:     rel.Notes,
		PubDate:   rel.PubDate,
		URL:       rel.URL,
		Signature: rel.SignatureEd25519,
	}
}

// ---------------------------------------------------------------------------
// GET /releases/latest/:target/:current_version
// ---------------------------------------------------------------------------

// manifestWire es el shape "Dynamic" (flat) que el plugin tauri-updater v2
// espera cuando el servidor responde UN solo target (ADR-005 §2.1).
//
// OJO — por qué flat y NO un map `platforms`: el plugin v2, al recibir una
// respuesta CON campo `platforms`, la trata como "Static format" y busca la
// key `"{os}-{arch}"` (ej. "windows-x86_64") con match EXACTO. Como nosotros
// codificamos el target en la URL ({{target}}="windows") y servimos un solo
// release, devolver un map keyed por "windows" NO matchearía "windows-x86_64"
// → el updater rechazaría TODO update (TargetsNotFound). El formato flat
// (sin `platforms`, con `url`+`signature` al tope) hace que el plugin tome el
// entry directo, sin matching de key. Verificado contra tauri-plugin-updater
// 2.10.1: RemoteRelease::deserialize → si no hay `platforms` ⇒ Dynamic.
type manifestWire struct {
	Version   string    `json:"version"`
	Notes     string    `json:"notes"`
	PubDate   time.Time `json:"pub_date"`
	URL       string    `json:"url"`
	Signature string    `json:"signature"`
}

func (ctrl *Controller) handleGetLatest(c *gin.Context) {
	target := c.Param("target")
	currentVersion := c.Param("current_version")
	if target == "" || currentVersion == "" {
		utils.ErrorResponse(c, http.StatusBadRequest, errors.New("target y current_version requeridos"))
		return
	}
	// Channel sale del query param ?channel= o default 'stable'. El selector
	// en UI llega post-v1 (ADR-005 §2.3) pero el campo vive desde día 1.
	channel, ok := channelParam(c)
	if !ok {
		return
	}

	in := releasesApp.GetLatestInput{
		Target:         target,
		CurrentVersion: currentVersion,
		Channel:        channel,
	}
	// X-Tinta-Gym-ID es opcional. Si viene mal-formado, lo tratamos como
	// ausente — no merece 400, el updater puede no haber recibido el gym_id
	// todavía (sidecar pre-login) y igual queremos contestarle.
	if raw := strings.TrimSpace(c.GetHeader("X-Tinta-Gym-ID")); raw != "" {
		if gymID, err := uuid.Parse(raw); err == nil {
			in.GymID = &gymID
		}
	}

	out, err := ctrl.GetLatest.Execute(c.Request.Context(), in)
	if err != nil {
		utils.ErrorResponse(c, http.StatusInternalServerError, err)
		return
	}
	if out.NoUpdate || out.Release == nil {
		// 204: sin update para este cliente (ya está al día, fuera del bucket
		// de rollout, o target sin publicaciones). Tauri lo interpreta como
		// "no hay actualización" sin reintento agresivo.
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, toManifest(out.Release))
}

// ---------------------------------------------------------------------------
// GET /releases/version/:target/:version
// ---------------------------------------------------------------------------

func (ctrl *Controller) handleGetByVersion(c *gin.Context) {
	target := c.Param("target")
	version := c.Param("version")
	if target == "" || version == "" {
		utils.ErrorResponse(c, http.StatusBadRequest, errors.New("target y version requeridos"))
		return
	}
	channel, ok := channelParam(c)
	if !ok {
		return
	}
	rel, err := ctrl.GetByVersion.Execute(c.Request.Context(), target, channel, version)
	if err != nil {
		if errors.Is(err, releasesApp.ErrReleaseNotFound) {
			utils.ErrorResponse(c, http.StatusNotFound, err)
			return
		}
		utils.ErrorResponse(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, toManifest(rel))
}

// ---------------------------------------------------------------------------
// POST /admin/releases/:version/rollout  (shared-secret)
// ---------------------------------------------------------------------------

type rolloutWire struct {
	RolloutPercent *int   `json:"rollout_percent"`
	Channel        string `json:"channel"`
}

func (ctrl *Controller) handleSetRollout(c *gin.Context) {
	if !ctrl.authorizeAdmin(c) {
		return
	}
	var req rolloutWire
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ErrorResponse(c, http.StatusBadRequest, err)
		return
	}
	if req.RolloutPercent == nil {
		utils.ErrorResponse(c, http.StatusBadRequest, errors.New("rollout_percent requerido"))
		return
	}
	version := c.Param("version")
	err := ctrl.SetRollout.Execute(c.Request.Context(), releasesApp.SetReleaseRolloutInput{
		Version:        version,
		Channel:        req.Channel,
		RolloutPercent: *req.RolloutPercent,
	})
	if err != nil {
		switch {
		case errors.Is(err, releasesApp.ErrInvalidVersion),
			errors.Is(err, releasesApp.ErrInvalidRollout),
			errors.Is(err, releasesApp.ErrInvalidChannel):
			utils.ErrorResponse(c, http.StatusBadRequest, err)
		case errors.Is(err, releasesApp.ErrReleaseNotFound):
			utils.ErrorResponse(c, http.StatusNotFound, err)
		default:
			utils.ErrorResponse(c, http.StatusInternalServerError, err)
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"version":         strings.TrimPrefix(version, "v"),
		"rollout_percent": *req.RolloutPercent,
	})
}

// ---------------------------------------------------------------------------
// POST /admin/releases  (shared-secret)
// ---------------------------------------------------------------------------

type registerWire struct {
	Version          string    `json:"version"`
	TargetPlatform   string    `json:"target_platform"`
	Channel          string    `json:"channel"`
	URL              string    `json:"url"`
	SignatureEd25519 string    `json:"signature_ed25519"`
	Notes            string    `json:"notes"`
	RolloutPercent   int       `json:"rollout_percent"`
	ForceImmediate   bool      `json:"force_immediate"`
	PubDate          time.Time `json:"pub_date"`
}

func (ctrl *Controller) handleRegister(c *gin.Context) {
	if !ctrl.authorizeAdmin(c) {
		return
	}

	var req registerWire
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ErrorResponse(c, http.StatusBadRequest, err)
		return
	}
	rel, err := ctrl.RegisterRelease.Execute(c.Request.Context(), releasesApp.RegisterReleaseInput{
		Version:          req.Version,
		TargetPlatform:   req.TargetPlatform,
		Channel:          req.Channel,
		URL:              req.URL,
		SignatureEd25519: req.SignatureEd25519,
		Notes:            req.Notes,
		RolloutPercent:   req.RolloutPercent,
		ForceImmediate:   req.ForceImmediate,
		PubDate:          req.PubDate,
	})
	if err != nil {
		switch {
		case errors.Is(err, releasesApp.ErrInvalidVersion),
			errors.Is(err, releasesApp.ErrInvalidTarget),
			errors.Is(err, releasesApp.ErrInvalidURL),
			errors.Is(err, releasesApp.ErrInvalidSignature),
			errors.Is(err, releasesApp.ErrInvalidRollout),
			errors.Is(err, releasesApp.ErrInvalidChannel):
			utils.ErrorResponse(c, http.StatusBadRequest, err)
		case errors.Is(err, releasesApp.ErrAlreadyExists):
			// El (version, target, channel) ya estaba registrado — re-run del
			// pipeline. 409 (no 500) para que el workflow lo trate como
			// idempotente y no falle el job: el release ya está publicado.
			utils.ErrorResponse(c, http.StatusConflict, err)
		default:
			utils.ErrorResponse(c, http.StatusInternalServerError, err)
		}
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"id":              rel.ID,
		"version":         rel.Version,
		"target_platform": rel.TargetPlatform,
		"channel":         rel.Channel,
		"rollout_percent": rel.RolloutPercent,
	})
}
