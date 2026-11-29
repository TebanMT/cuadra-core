//go:build server && integration

package infraestructure_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/cuadra/cuadra-core/src/application/releases"
	"github.com/cuadra/cuadra-core/src/application/releases/infraestructure"
	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
	"github.com/cuadra/cuadra-core/src/shared/testutil"
)

func openTestDB(t *testing.T) (*gorm.DB, sharedDomain.UnitOfWork) {
	t.Helper()
	db := testutil.OpenPostgres(t)
	return db, sharedDomain.NewPostgresUnitOfWork(db)
}

// seedRelease inserta una fila directa para que RecentForTarget tenga algo
// que devolver. Devuelve la versión usada para que el caller la chequee.
func seedRelease(t *testing.T, db *gorm.DB, version, target, channel string, pubDate time.Time, rollout int) uuid.UUID {
	t.Helper()
	id := uuid.New()
	err := db.Exec(`
		INSERT INTO releases (id, version, target_platform, channel, url,
		                      signature_ed25519, pub_date, notes,
		                      rollout_percent, force_immediate)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, FALSE)`,
		id, version, target, channel,
		"https://releases.entinta.app/test/"+version+".exe",
		"sig-"+version, pubDate, "test", rollout).Error
	if err != nil {
		t.Fatalf("seed release: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec(`DELETE FROM releases WHERE id = ?`, id).Error })
	return id
}

func TestPostgres_RecentForTarget_NingunaFila(t *testing.T) {
	db, uow := openTestDB(t)
	store := infraestructure.NewPostgresStore()
	// Limpiamos cualquier residuo del target sintético antes de medir.
	target := "test-empty-" + uuid.NewString()
	tx, _ := uow.Query(context.Background())
	got, err := store.RecentForTarget(tx, target, "stable", 5)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("esperaba vacío, got %+v", got)
	}
	_ = db // mantenemos handle por si limpieza fuera necesaria
}

func TestPostgres_RecentForTarget_DevuelveMasReciente(t *testing.T) {
	db, uow := openTestDB(t)
	store := infraestructure.NewPostgresStore()
	// target único por test para no chocar con datos preexistentes.
	target := "test-" + uuid.NewString()
	old := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Microsecond)
	newer := time.Now().Add(-1 * time.Hour).UTC().Truncate(time.Microsecond)
	seedRelease(t, db, "1.0.0", target, "stable", old, 100)
	seedRelease(t, db, "1.1.0", target, "stable", newer, 100)

	tx, _ := uow.Query(context.Background())
	rels, err := store.RecentForTarget(tx, target, "stable", 5)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(rels) != 2 || rels[0].Version != "1.1.0" || rels[1].Version != "1.0.0" {
		t.Errorf("esperaba [1.1.0 1.0.0], got %+v", rels)
	}
}

func TestPostgres_RecentForTarget_FiltraCanal(t *testing.T) {
	db, uow := openTestDB(t)
	store := infraestructure.NewPostgresStore()
	target := "test-" + uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	seedRelease(t, db, "1.0.0-beta", target, "beta", now, 100)
	seedRelease(t, db, "0.9.0", target, "stable", now.Add(-72*time.Hour), 100)

	tx, _ := uow.Query(context.Background())

	stable, err := store.RecentForTarget(tx, target, "stable", 5)
	if err != nil {
		t.Fatalf("err stable: %v", err)
	}
	if len(stable) != 1 || stable[0].Version != "0.9.0" {
		t.Errorf("stable: got %+v", stable)
	}

	beta, err := store.RecentForTarget(tx, target, "beta", 5)
	if err != nil {
		t.Fatalf("err beta: %v", err)
	}
	if len(beta) != 1 || beta[0].Version != "1.0.0-beta" {
		t.Errorf("beta: got %+v", beta)
	}
	_ = db
}

func TestPostgres_Insert_RoundTrip(t *testing.T) {
	_, uow := openTestDB(t)
	store := infraestructure.NewPostgresStore()
	target := "test-" + uuid.NewString()
	rel := releases.Release{
		ID:               uuid.New(),
		Version:          "2.0.0",
		TargetPlatform:   target,
		Channel:          "stable",
		URL:              "https://releases.entinta.app/win/x.exe",
		SignatureEd25519: "deadbeef",
		PubDate:          time.Now().UTC().Truncate(time.Microsecond),
		Notes:            "test",
		RolloutPercent:   5,
	}
	if err := uow.Command(context.Background(), func(tx sharedDomain.Transaction) error {
		return store.Insert(tx, rel)
	}); err != nil {
		t.Fatalf("insert: %v", err)
	}
	t.Cleanup(func() {
		db, _ := openTestDB(t)
		_ = db.Exec(`DELETE FROM releases WHERE id = ?`, rel.ID).Error
	})

	tx, _ := uow.Query(context.Background())
	got, err := store.ByVersion(tx, target, "stable", "2.0.0")
	if err != nil {
		t.Fatalf("read-back: %v", err)
	}
	if got == nil || got.Version != "2.0.0" || got.RolloutPercent != 5 {
		t.Errorf("read-back: got %+v", got)
	}
}

func TestPostgres_SetRollout_YByVersion(t *testing.T) {
	db, uow := openTestDB(t)
	store := infraestructure.NewPostgresStore()
	target := "test-" + uuid.NewString()
	version := "7.7." + uuid.NewString()[:4]
	seedRelease(t, db, version, target, "stable", time.Now().UTC(), 0)

	var n int64
	if err := uow.Command(context.Background(), func(tx sharedDomain.Transaction) error {
		var err error
		n, err = store.SetRollout(tx, version, "stable", 100)
		return err
	}); err != nil {
		t.Fatalf("set rollout: %v", err)
	}
	if n != 1 {
		t.Fatalf("filas = %d, want 1", n)
	}
	tx, _ := uow.Query(context.Background())
	got, err := store.ByVersion(tx, target, "stable", version)
	if err != nil || got == nil || got.RolloutPercent != 100 {
		t.Fatalf("got %+v err=%v", got, err)
	}
	missing, err := store.ByVersion(tx, target, "stable", "0.0.0-nada")
	if err != nil || missing != nil {
		t.Fatalf("inexistente → nil, got %+v err=%v", missing, err)
	}
}
