package releases

import (
	"context"
	"errors"
	"strings"

	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
)

// ErrReleaseNotFound = no hay release registrado con esa versión (y canal).
var ErrReleaseNotFound = errors.New("no hay release con esa versión")

// SetReleaseRollout cambia a quién se le ofrece una versión ya registrada.
// El pipeline registra cada versión en rollout 0 (sólo gyms piloto); cuando
// el piloto la valida, el workflow «Liberar versión» la sube a 100.
type SetReleaseRollout struct {
	writer Writer
	uow    sharedDomain.UnitOfWork
}

func NewSetReleaseRollout(writer Writer, uow sharedDomain.UnitOfWork) *SetReleaseRollout {
	return &SetReleaseRollout{writer: writer, uow: uow}
}

type SetReleaseRolloutInput struct {
	Version        string
	Channel        string
	RolloutPercent int
}

func (u *SetReleaseRollout) Execute(ctx context.Context, in SetReleaseRolloutInput) error {
	version := strings.TrimPrefix(strings.TrimSpace(in.Version), "v")
	if version == "" {
		return ErrInvalidVersion
	}
	if in.RolloutPercent < 0 || in.RolloutPercent > 100 {
		return ErrInvalidRollout
	}
	channel := in.Channel
	if channel == "" {
		channel = "stable"
	}
	if channel != "stable" && channel != "beta" {
		return ErrInvalidChannel
	}
	return u.uow.Command(ctx, func(tx sharedDomain.Transaction) error {
		n, err := u.writer.SetRollout(tx, version, channel, in.RolloutPercent)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrReleaseNotFound
		}
		return nil
	})
}

// GetReleaseByVersion devuelve el manifest de una versión exacta. El desktop
// lo pide para bajar el instalador de la versión que tiene instalada y
// verificar su firma ANTES de actualizar: si la versión nueva no arranca,
// reinstala ésa.
type GetReleaseByVersion struct {
	reader Reader
	uow    sharedDomain.UnitOfWork
}

func NewGetReleaseByVersion(reader Reader, uow sharedDomain.UnitOfWork) *GetReleaseByVersion {
	return &GetReleaseByVersion{reader: reader, uow: uow}
}

func (u *GetReleaseByVersion) Execute(ctx context.Context, target, channel, version string) (*Release, error) {
	tx, err := u.uow.Query(ctx)
	defer sharedDomain.CloseQuery(tx)
	if err != nil {
		return nil, err
	}
	rel, err := u.reader.ByVersion(tx, target, channel, strings.TrimPrefix(version, "v"))
	if err != nil {
		return nil, err
	}
	if rel == nil {
		return nil, ErrReleaseNotFound
	}
	return rel, nil
}
