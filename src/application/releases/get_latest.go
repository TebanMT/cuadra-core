package releases

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"strconv"
	"strings"

	"github.com/google/uuid"

	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
)

// recentLimit acota cuántos releases recorre GetLatest buscando el primero
// que le toca al gym. Con un piloto a la vez, el general está a 1-2 filas.
const recentLimit = 20

// GetLatestInput es lo que el handler pasa al use case después de parsear
// la URL + headers. GymID es opcional (puntero) — vino sólo si el cliente
// mandó X-Tinta-Gym-ID.
type GetLatestInput struct {
	Target         string
	CurrentVersion string
	Channel        string // 'stable' o 'beta'; default 'stable' lo aplica el handler
	GymID          *uuid.UUID
}

// GetLatestOutput es lo que devuelve el use case. NoUpdate=true significa
// 204 al cliente — sea porque no hay release publicado para ese target,
// ninguno le toca a ese gym, o el cliente ya está en esa versión o una más
// nueva. El handler traduce el shape al manifest de Tauri.
type GetLatestOutput struct {
	NoUpdate bool
	Release  *Release
}

// GetLatest recorre los releases recientes de (target, channel) y, de los que
// le tocan a ese gym (piloto o bucket de rollout), ofrece la versión MÁS ALTA
// — no la más reciente por fecha — sólo si es más nueva que la que ya tiene.
type GetLatest struct {
	reader Reader
	uow    sharedDomain.UnitOfWork
	pilot  map[uuid.UUID]bool
}

func NewGetLatest(reader Reader, uow sharedDomain.UnitOfWork) *GetLatest {
	return &GetLatest{reader: reader, uow: uow}
}

// WithPilotGyms fija los gyms piloto (TINTA_RELEASE_PILOT_GYMS): reciben
// cada release en cuanto se registra, aunque esté en rollout 0. Los demás lo
// reciben hasta que se libera (rollout 100). Así una versión nueva corre
// primero en la recepción del gym propio antes de llegar a los clientes.
func (u *GetLatest) WithPilotGyms(ids []uuid.UUID) *GetLatest {
	u.pilot = make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		u.pilot[id] = true
	}
	return u
}

func (u *GetLatest) Execute(ctx context.Context, in GetLatestInput) (*GetLatestOutput, error) {
	tx, err := u.uow.Query(ctx)
	defer sharedDomain.CloseQuery(tx)
	if err != nil {
		return nil, err
	}
	recent, err := u.reader.RecentForTarget(tx, in.Target, in.Channel, recentLimit)
	if err != nil {
		return nil, err
	}
	// La versión más alta que le toca decide. Por número y no por pub_date:
	// un registro tardío de una versión vieja (registro manual, rama de
	// mantenimiento) no debe taparle la nueva a nadie.
	var best *Release
	for i := range recent {
		if !u.eligible(recent[i], in.GymID) {
			continue
		}
		if best == nil || higherVersion(recent[i].Version, best.Version) {
			best = &recent[i]
		}
	}
	// Si no es más nueva que la instalada, el cliente ya está al día (o
	// adelante, p.ej. un piloto) → 204.
	if best == nil || compareVersions(best.Version, in.CurrentVersion) <= 0 {
		return &GetLatestOutput{NoUpdate: true}, nil
	}
	return &GetLatestOutput{NoUpdate: false, Release: best}, nil
}

// higherVersion: a es mayor que b. Una versión que no parsea nunca le gana
// a una que sí; entre dos que no parsean se queda la primera (la más
// reciente por fecha, por el orden del reader).
func higherVersion(a, b string) bool {
	_, okA := parseVersion(a)
	_, okB := parseVersion(b)
	switch {
	case okA && okB:
		return compareVersions(a, b) > 0
	case okA:
		return true
	default:
		return false
	}
}

func (u *GetLatest) eligible(rel Release, gymID *uuid.UUID) bool {
	if gymID != nil && u.pilot[*gymID] {
		return true
	}
	return inRolloutBucket(rel.RolloutPercent, gymID)
}

// inRolloutBucket decide si este gym recibe el release dado un
// rollout_percent (ADR-005 §2.4).
//
//   - rollout == 100 → siempre se ofrece (release general).
//   - rollout == 0   → sólo a los gyms piloto (los filtra eligible antes).
//   - 0 < rollout < 100:
//   - con gym_id: hash(gym_id) % 100 < rollout. Determinista — el
//     mismo gym siempre cae en el mismo bucket, no oscila entre
//     versiones cuando el % cambia.
//   - sin gym_id: NO se ofrece. El cliente debe identificarse vía
//     X-Tinta-Gym-ID para entrar al staged.
func inRolloutBucket(rolloutPercent int, gymID *uuid.UUID) bool {
	if rolloutPercent >= 100 {
		return true
	}
	if rolloutPercent <= 0 {
		return false
	}
	if gymID == nil {
		return false
	}
	return hashGymBucket(*gymID) < uint32(rolloutPercent)
}

// hashGymBucket proyecta gym_id a un bucket [0,100). SHA-256 es overkill
// para distribución pero es lo que ya tenemos en `crypto/sha256` y nos da
// uniformidad sin esfuerzo. Los primeros 4 bytes alcanzan.
func hashGymBucket(gymID uuid.UUID) uint32 {
	sum := sha256.Sum256(gymID[:])
	return binary.BigEndian.Uint32(sum[:4]) % 100
}

// compareVersions compara dos versiones "1.2.10" numéricamente (1.2.10 >
// 1.2.9, cosa que la comparación de strings hace al revés). Ignora un
// prefijo "v" y el sufijo pre-release ("-beta.1"). Si alguna no parsea,
// sólo distingue igual (0) de distinta (1) — el comportamiento previo.
func compareVersions(a, b string) int {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	if !okA || !okB {
		if a == b {
			return 0
		}
		return 1
	}
	for i := 0; i < 3; i++ {
		switch {
		case pa[i] > pb[i]:
			return 1
		case pa[i] < pb[i]:
			return -1
		}
	}
	return 0
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
