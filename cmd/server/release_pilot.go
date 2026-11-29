//go:build server

package main

import (
	"log"
	"strings"

	"github.com/google/uuid"
)

// parsePilotGyms lee TINTA_RELEASE_PILOT_GYMS: UUIDs de gym separados por
// coma. Esos gyms reciben cada versión nueva del desktop en cuanto se
// publica; el resto, hasta que se libera con el workflow «Liberar versión».
// Un valor que no es UUID se ignora con un aviso (no tumba el arranque).
func parsePilotGyms(raw string) []uuid.UUID {
	var out []uuid.UUID
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := uuid.Parse(part)
		if err != nil {
			log.Printf("[releases] TINTA_RELEASE_PILOT_GYMS: %q no es un UUID, se ignora", part)
			continue
		}
		out = append(out, id)
	}
	if len(out) == 0 {
		log.Printf("[releases] sin gyms piloto (TINTA_RELEASE_PILOT_GYMS vacío): una versión en rollout 0 no le llega a nadie hasta liberarla")
	} else {
		log.Printf("[releases] %d gym(s) piloto para versiones nuevas del desktop", len(out))
	}
	return out
}
