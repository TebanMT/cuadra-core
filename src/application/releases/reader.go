package releases

import (
	"time"

	"github.com/google/uuid"

	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
)

// Release es la fila de la tabla `releases` proyectada al dominio. Coincide
// con el shape del manifest de Tauri (más metadata interna: rollout_percent,
// force_immediate, channel) — el wire DTO se arma en el handler.
type Release struct {
	ID               uuid.UUID
	Version          string
	TargetPlatform   string
	Channel          string
	URL              string
	SignatureEd25519 string
	PubDate          time.Time
	Notes            string
	RolloutPercent   int
	ForceImmediate   bool
}

// Reader lee releases publicados. El use case GetLatest recorre los más
// recientes (pub_date DESC) para un target+channel y se queda con el primero
// que le toca a ese gym: así un release que todavía sólo es para los gyms
// piloto no le quita la actualización general a los demás. Se mantiene como
// interfaz para que los tests puedan inyectar un fake sin montar Postgres.
type Reader interface {
	// RecentForTarget devuelve hasta `limit` releases NO soft-deleted de
	// (target, channel), del más reciente al más viejo. Vacío si no hay.
	RecentForTarget(tx sharedDomain.Transaction, target, channel string, limit int) ([]Release, error)
	// ByVersion devuelve el release exacto de (target, channel, version) o
	// (nil, nil) si no existe. Lo usa el desktop para bajar y verificar el
	// instalador de SU versión actual antes de actualizar (vuelta atrás).
	ByVersion(tx sharedDomain.Transaction, target, channel, version string) (*Release, error)
}

// Writer es la mutación admin que llama el pipeline al publicar y al liberar.
// Insert registra un release nuevo; SetRollout cambia a quién se le ofrece
// (0 = sólo gyms piloto, 100 = todos). Detener un release roto = «Liberar
// versión» con rollout 0 (cuadra-desktop docs/release.md §3.1); el arreglo
// para quien ya lo instaló es una versión nueva, nunca una más vieja.
type Writer interface {
	Insert(tx sharedDomain.Transaction, r Release) error
	// SetRollout actualiza rollout_percent de todos los targets de
	// (version, channel). Devuelve cuántas filas cambió.
	SetRollout(tx sharedDomain.Transaction, version, channel string, percent int) (int64, error)
}
