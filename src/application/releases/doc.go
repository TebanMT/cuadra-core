// Package releases vive en src/application/ (no en src/modules/) porque no
// es un Bounded Context: no tiene agregados, no tiene reglas de dominio que
// hagan invariantes, no hay flujo de comandos del operador del gym contra
// el modelo. Es un read-side del manifest de Tauri updater + una mutación
// administrativa que escribe el pipeline de release (no un operador).
//
// La superficie HTTP:
//
//   - GET  /api/v1/releases/latest/:target/:current_version
//     Público (no requiere JWT). Lo consulta el binario Tauri al boot y
//     cada ~6h con su target + versión actual. Sin auth porque el pubkey
//     ed25519 va embebido en el binario y la firma del payload lo protege;
//     un atacante MITM no puede inyectar un instalador válido sin la llave
//     privada.
//
//   - GET  /api/v1/releases/version/:target/:version
//     Público. Manifest de una versión exacta: el desktop baja y verifica
//     el instalador de la versión que tiene ANTES de actualizar, para
//     poder volver a ella si la nueva no arranca.
//
//   - POST /api/v1/admin/releases
//
//   - POST /api/v1/admin/releases/:version/rollout
//     Autenticados con un shared secret (env var RELEASES_ADMIN_TOKEN). El
//     pipeline registra cada versión en rollout 0 y el workflow «Liberar
//     versión» la sube a 100. NO usan JWT porque el pipeline no es un
//     usuario de un gym.
//
// A quién se le ofrece cada versión: los gyms piloto
// (TINTA_RELEASE_PILOT_GYMS, vía el header X-Tinta-Gym-ID) la reciben en
// cuanto se registra; el resto según rollout_percent (100 = todos; entre 1
// y 99, hash(gym_id) % 100 decide). Si la más nueva todavía no le toca a un
// gym, se le ofrece la más nueva que sí le toca — nunca una más vieja que
// la que tiene.
package releases
