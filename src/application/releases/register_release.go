package releases

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
)

// RegisterReleaseInput es lo que recibe el endpoint admin desde el pipeline
// de GitHub Actions al subir un manifest nuevo. version + target_platform +
// channel forman la unique key — re-postear el mismo set falla con UNIQUE
// constraint (intencional: hace al pipeline idempotente sólo por re-tag).
//
// rollout_percent: el pipeline registra en 0 (sólo gyms piloto, ver
// get_latest) y el workflow «Liberar versión» lo sube a 100 cuando el piloto
// la valida. Un hotfix urgente puede registrarse directo en 100.
type RegisterReleaseInput struct {
	Version          string
	TargetPlatform   string
	Channel          string
	URL              string
	SignatureEd25519 string
	Notes            string
	RolloutPercent   int
	ForceImmediate   bool
	PubDate          time.Time
}

var (
	ErrInvalidVersion   = errors.New("version requerido")
	ErrInvalidTarget    = errors.New("target_platform requerido")
	ErrInvalidURL       = errors.New("url requerido")
	ErrInvalidSignature = errors.New("signature_ed25519 requerido")
	ErrInvalidRollout   = errors.New("rollout_percent fuera de [0,100]")
	ErrInvalidChannel   = errors.New("channel debe ser 'stable' o 'beta'")
	// ErrAlreadyExists = el (version, target_platform, channel) ya existe (el
	// UNIQUE de la migración 026). Re-postear el mismo set es idempotente desde
	// la óptica del pipeline (un re-run del mismo tag), así que el handler lo
	// mapea a 409 en vez de 500 — el release ya quedó registrado, no es error.
	ErrAlreadyExists = errors.New("release con esa version+target+channel ya existe")
)

type RegisterRelease struct {
	writer Writer
	uow    sharedDomain.UnitOfWork
}

func NewRegisterRelease(writer Writer, uow sharedDomain.UnitOfWork) *RegisterRelease {
	return &RegisterRelease{writer: writer, uow: uow}
}

func (u *RegisterRelease) Execute(ctx context.Context, in RegisterReleaseInput) (*Release, error) {
	if in.Version == "" {
		return nil, ErrInvalidVersion
	}
	if in.TargetPlatform == "" {
		return nil, ErrInvalidTarget
	}
	if in.URL == "" {
		return nil, ErrInvalidURL
	}
	if in.SignatureEd25519 == "" {
		return nil, ErrInvalidSignature
	}
	if in.RolloutPercent < 0 || in.RolloutPercent > 100 {
		return nil, ErrInvalidRollout
	}
	channel := in.Channel
	if channel == "" {
		channel = "stable"
	}
	if channel != "stable" && channel != "beta" {
		return nil, ErrInvalidChannel
	}
	if in.PubDate.IsZero() {
		in.PubDate = time.Now().UTC()
	}

	rel := Release{
		ID:               uuid.New(),
		Version:          in.Version,
		TargetPlatform:   in.TargetPlatform,
		Channel:          channel,
		URL:              in.URL,
		SignatureEd25519: in.SignatureEd25519,
		PubDate:          in.PubDate,
		Notes:            in.Notes,
		RolloutPercent:   in.RolloutPercent,
		ForceImmediate:   in.ForceImmediate,
	}
	if err := u.uow.Command(ctx, func(tx sharedDomain.Transaction) error {
		return u.writer.Insert(tx, rel)
	}); err != nil {
		return nil, err
	}
	return &rel, nil
}
