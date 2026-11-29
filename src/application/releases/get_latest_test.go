package releases

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
)

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

type fakeTx struct{}

func (fakeTx) Execute(fn func(tx sharedDomain.Transaction) error) error { return fn(fakeTx{}) }

type fakeUoW struct{}

func (fakeUoW) Begin(_ context.Context) (sharedDomain.Transaction, error) { return fakeTx{}, nil }
func (fakeUoW) Commit(_ sharedDomain.Transaction) error                   { return nil }
func (fakeUoW) Rollback(_ sharedDomain.Transaction) error                 { return nil }
func (fakeUoW) Query(_ context.Context) (sharedDomain.Transaction, error) { return fakeTx{}, nil }
func (fakeUoW) Command(_ context.Context, fn func(tx sharedDomain.Transaction) error) error {
	return fn(fakeTx{})
}

type fakeReader struct {
	rel  *Release  // atajo: un solo release
	rels []Release // varios, del más reciente al más viejo (gana sobre rel)
	err  error
}

func (f *fakeReader) RecentForTarget(_ sharedDomain.Transaction, _, _ string, _ int) ([]Release, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.rels != nil {
		return f.rels, nil
	}
	if f.rel != nil {
		return []Release{*f.rel}, nil
	}
	return nil, nil
}

func (f *fakeReader) ByVersion(_ sharedDomain.Transaction, _, _, version string) (*Release, error) {
	for i := range f.rels {
		if f.rels[i].Version == version {
			return &f.rels[i], nil
		}
	}
	return nil, f.err
}

// ---------------------------------------------------------------------------
// inRolloutBucket
// ---------------------------------------------------------------------------

func TestInRolloutBucket_Boundaries(t *testing.T) {
	someGym := uuid.New()
	cases := []struct {
		name    string
		rollout int
		gymID   *uuid.UUID
		want    bool
	}{
		{"100 sin gym ofrece GA", 100, nil, true},
		{"100 con gym ofrece GA", 100, &someGym, true},
		{"0 nunca ofrece (con gym)", 0, &someGym, false},
		{"0 nunca ofrece (sin gym)", 0, nil, false},
		{"50 sin gym no ofrece — exige identificarse", 50, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := inRolloutBucket(tc.rollout, tc.gymID)
			if got != tc.want {
				t.Errorf("inRolloutBucket(%d, %v) = %v, want %v", tc.rollout, tc.gymID, got, tc.want)
			}
		})
	}
}

// El bucket del gym es determinista — el mismo gym_id siempre cae en el
// mismo bucket sin importar cuántas veces le preguntes. Esto es el contrato
// que sostiene "no oscila entre versiones cuando el % cambia" del ADR §2.4.
func TestInRolloutBucket_Deterministic(t *testing.T) {
	gymID := uuid.New()
	first := hashGymBucket(gymID)
	for i := 0; i < 50; i++ {
		if got := hashGymBucket(gymID); got != first {
			t.Errorf("hashGymBucket no determinista en iter %d: got %d, want %d", i, got, first)
		}
	}
}

// Con muchos gyms distintos, la distribución por bucket cubre todo [0,100).
// No buscamos uniformidad estricta (eso es propiedad del hash), sólo que no
// haya un bug obvio que mappee todo al mismo bucket.
func TestInRolloutBucket_DistribuyeAcrossBuckets(t *testing.T) {
	seen := map[uint32]bool{}
	for i := 0; i < 5000; i++ {
		seen[hashGymBucket(uuid.New())] = true
	}
	// Esperamos al menos 50 buckets distintos cubiertos con 5k samples.
	if len(seen) < 50 {
		t.Errorf("buckets distintos vistos = %d, esperaba >= 50 (hash colapsa?)", len(seen))
	}
}

// Si rollout_percent == 50, deberíamos ver ~50% de gyms incluidos en una
// muestra grande. Toleramos ±5pp para evitar flakiness; el hash es
// determinista pero la muestra de UUIDs random tiene varianza.
func TestInRolloutBucket_50PercentRoughlySplit(t *testing.T) {
	in := 0
	const n = 5000
	for i := 0; i < n; i++ {
		gymID := uuid.New()
		if inRolloutBucket(50, &gymID) {
			in++
		}
	}
	ratio := float64(in) / float64(n)
	if ratio < 0.45 || ratio > 0.55 {
		t.Errorf("ratio incluidos = %.3f, esperaba ~0.50 (±0.05)", ratio)
	}
}

// ---------------------------------------------------------------------------
// GetLatest.Execute
// ---------------------------------------------------------------------------

func TestGetLatest_SinReleasePublicado(t *testing.T) {
	uc := NewGetLatest(&fakeReader{rel: nil}, fakeUoW{})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "x86_64-pc-windows-msvc", CurrentVersion: "1.0.0", Channel: "stable",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !out.NoUpdate {
		t.Errorf("esperaba NoUpdate=true sin releases publicados, got %+v", out)
	}
}

func TestGetLatest_ClienteAlDia(t *testing.T) {
	rel := &Release{Version: "1.2.3", RolloutPercent: 100}
	uc := NewGetLatest(&fakeReader{rel: rel}, fakeUoW{})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "x86_64-pc-windows-msvc", CurrentVersion: "1.2.3", Channel: "stable",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !out.NoUpdate {
		t.Errorf("cliente ya en la última versión → NoUpdate=true, got %+v", out)
	}
}

func TestGetLatest_OfreceUpdate_RolloutCompleto(t *testing.T) {
	rel := &Release{Version: "1.2.4", RolloutPercent: 100, TargetPlatform: "x86_64-pc-windows-msvc"}
	uc := NewGetLatest(&fakeReader{rel: rel}, fakeUoW{})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "x86_64-pc-windows-msvc", CurrentVersion: "1.2.3", Channel: "stable",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if out.NoUpdate || out.Release == nil {
		t.Errorf("esperaba Release ofrecido, got %+v", out)
	}
}

func TestGetLatest_StagedRollout_GymFueraDelBucket(t *testing.T) {
	// rollout=0 garantiza que ningún gym entre, sin depender del hash.
	rel := &Release{Version: "1.2.4", RolloutPercent: 0}
	uc := NewGetLatest(&fakeReader{rel: rel}, fakeUoW{})
	gymID := uuid.New()
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "x86_64-pc-windows-msvc", CurrentVersion: "1.2.3", Channel: "stable", GymID: &gymID,
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !out.NoUpdate {
		t.Errorf("rollout=0 → NoUpdate aunque haya gym_id, got %+v", out)
	}
}

func TestGetLatest_ReaderError_Propaga(t *testing.T) {
	boom := errors.New("db reventó")
	uc := NewGetLatest(&fakeReader{err: boom}, fakeUoW{})
	_, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "x86_64-pc-windows-msvc", CurrentVersion: "1.2.3", Channel: "stable",
	})
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, esperaba propagar reader error", err)
	}
}

// ---------------------------------------------------------------------------
// Piloto + respaldo a la versión general
// ---------------------------------------------------------------------------

func TestGetLatest_Piloto_RecibeReleaseEnRolloutCero(t *testing.T) {
	pilot := uuid.New()
	reader := &fakeReader{rels: []Release{
		{Version: "1.2.11", RolloutPercent: 0},
		{Version: "1.2.10", RolloutPercent: 100},
	}}
	uc := NewGetLatest(reader, fakeUoW{}).WithPilotGyms([]uuid.UUID{pilot})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "windows", CurrentVersion: "1.2.10", Channel: "stable", GymID: &pilot,
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if out.NoUpdate || out.Release == nil || out.Release.Version != "1.2.11" {
		t.Fatalf("el piloto debe recibir 1.2.11, got %+v", out)
	}
}

func TestGetLatest_NoPiloto_CaeALaUltimaGeneral(t *testing.T) {
	pilot, other := uuid.New(), uuid.New()
	reader := &fakeReader{rels: []Release{
		{Version: "1.2.11", RolloutPercent: 0},
		{Version: "1.2.10", RolloutPercent: 100},
	}}
	uc := NewGetLatest(reader, fakeUoW{}).WithPilotGyms([]uuid.UUID{pilot})
	for _, gym := range []*uuid.UUID{&other, nil} {
		out, err := uc.Execute(context.Background(), GetLatestInput{
			Target: "windows", CurrentVersion: "1.2.8", Channel: "stable", GymID: gym,
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if out.NoUpdate || out.Release == nil || out.Release.Version != "1.2.10" {
			t.Fatalf("gym %v: debe recibir la general 1.2.10, got %+v", gym, out)
		}
	}
}

func TestGetLatest_NoPiloto_YaEnLaGeneral_204(t *testing.T) {
	other := uuid.New()
	reader := &fakeReader{rels: []Release{
		{Version: "1.2.11", RolloutPercent: 0},
		{Version: "1.2.10", RolloutPercent: 100},
	}}
	uc := NewGetLatest(reader, fakeUoW{}).WithPilotGyms([]uuid.UUID{uuid.New()})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "windows", CurrentVersion: "1.2.10", Channel: "stable", GymID: &other,
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !out.NoUpdate {
		t.Fatalf("ya está en la general → 204, got %+v", out)
	}
}

func TestGetLatest_NuncaOfreceUnaVersionMasVieja(t *testing.T) {
	// Un gym que instaló a mano la del piloto no debe recibir la general vieja.
	reader := &fakeReader{rels: []Release{
		{Version: "1.2.11", RolloutPercent: 0},
		{Version: "1.2.10", RolloutPercent: 100},
	}}
	uc := NewGetLatest(reader, fakeUoW{})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "windows", CurrentVersion: "1.2.11", Channel: "stable",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !out.NoUpdate {
		t.Fatalf("versión instalada más nueva que la general → 204, got %+v", out)
	}
}

func TestGetLatest_EligeLaVersionMasAlta_NoLaMasReciente(t *testing.T) {
	// 1.2.9 se registró tarde (pub_date más nuevo): no debe tapar a 1.2.11.
	reader := &fakeReader{rels: []Release{
		{Version: "1.2.9", RolloutPercent: 100},
		{Version: "1.2.11", RolloutPercent: 100},
		{Version: "1.2.10", RolloutPercent: 100},
	}}
	uc := NewGetLatest(reader, fakeUoW{})
	for _, current := range []string{"1.2.8", "1.2.10"} {
		out, err := uc.Execute(context.Background(), GetLatestInput{
			Target: "windows", CurrentVersion: current, Channel: "stable",
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if out.NoUpdate || out.Release == nil || out.Release.Version != "1.2.11" {
			t.Fatalf("desde %s debe recibir 1.2.11, got %+v", current, out)
		}
	}
}

func TestGetLatest_VersionQueNoParseaNoLeGanaAUnaValida(t *testing.T) {
	reader := &fakeReader{rels: []Release{
		{Version: "nightly", RolloutPercent: 100},
		{Version: "1.2.11", RolloutPercent: 100},
	}}
	uc := NewGetLatest(reader, fakeUoW{})
	out, err := uc.Execute(context.Background(), GetLatestInput{
		Target: "windows", CurrentVersion: "1.2.10", Channel: "stable",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if out.NoUpdate || out.Release == nil || out.Release.Version != "1.2.11" {
		t.Fatalf("debe recibir 1.2.11, got %+v", out)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.10", "1.2.9", 1},
		{"1.2.9", "1.2.10", -1},
		{"1.2.10", "1.2.10", 0},
		{"v1.3.0", "1.2.99", 1},
		{"2.0.0-beta.1", "1.9.9", 1},
		{"1.2", "1.2.0", 0},
		{"raro", "raro", 0},
		{"raro", "1.0.0", 1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// SetReleaseRollout / GetReleaseByVersion
// ---------------------------------------------------------------------------

type fakeWriter struct {
	rows    int64
	version string
	channel string
	percent int
}

func (f *fakeWriter) Insert(_ sharedDomain.Transaction, _ Release) error { return nil }
func (f *fakeWriter) SetRollout(_ sharedDomain.Transaction, version, channel string, percent int) (int64, error) {
	f.version, f.channel, f.percent = version, channel, percent
	return f.rows, nil
}

func TestSetReleaseRollout(t *testing.T) {
	w := &fakeWriter{rows: 1}
	uc := NewSetReleaseRollout(w, fakeUoW{})
	if err := uc.Execute(context.Background(), SetReleaseRolloutInput{Version: "v1.2.11", RolloutPercent: 100}); err != nil {
		t.Fatalf("err: %v", err)
	}
	if w.version != "1.2.11" || w.channel != "stable" || w.percent != 100 {
		t.Fatalf("writer recibió %+v", w)
	}
	if err := uc.Execute(context.Background(), SetReleaseRolloutInput{Version: "1.2.11", RolloutPercent: 101}); !errors.Is(err, ErrInvalidRollout) {
		t.Fatalf("101 → ErrInvalidRollout, got %v", err)
	}
	w.rows = 0
	if err := uc.Execute(context.Background(), SetReleaseRolloutInput{Version: "9.9.9", RolloutPercent: 100}); !errors.Is(err, ErrReleaseNotFound) {
		t.Fatalf("sin filas → ErrReleaseNotFound, got %v", err)
	}
}

func TestGetReleaseByVersion(t *testing.T) {
	reader := &fakeReader{rels: []Release{{Version: "1.2.10", URL: "https://dl.entinta.app/desktop/v1.2.10/Tinta-Setup.exe"}}}
	uc := NewGetReleaseByVersion(reader, fakeUoW{})
	rel, err := uc.Execute(context.Background(), "windows", "stable", "v1.2.10")
	if err != nil || rel.Version != "1.2.10" {
		t.Fatalf("rel=%+v err=%v", rel, err)
	}
	if _, err := uc.Execute(context.Background(), "windows", "stable", "1.0.0"); !errors.Is(err, ErrReleaseNotFound) {
		t.Fatalf("inexistente → ErrReleaseNotFound, got %v", err)
	}
}
