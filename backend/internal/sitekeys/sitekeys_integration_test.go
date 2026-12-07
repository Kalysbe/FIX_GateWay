//go:build integration

package sitekeys

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/fix-gateway/backend/internal/platform/migrate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSiteKeysStoreOnlyTheHash(t *testing.T) {
	dsn := os.Getenv("SECURITY_AUDIT_DATABASE_URL")
	if dsn == "" {
		t.Skip("disposable security database required")
	}
	if err := migrate.Up(dsn, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := NewStore(pool)
	name := "site-" + uuid.NewString()[:8]

	key, raw, err := store.Create(ctx, "  "+name+"  ", "Сайт биржи", "operator")
	if err != nil {
		t.Fatal(err)
	}
	if key.Name != name || !strings.HasPrefix(raw, "kse_site_") || len(raw) != len("kse_site_")+64 || !strings.HasPrefix(raw, key.KeyPrefix) {
		t.Fatalf("issued %+v %q", key, raw)
	}
	var stored int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM site_keys WHERE key_prefix=$1 OR position($2 in key_prefix)>0`, raw, raw[len(key.KeyPrefix):]).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("the key itself must not be stored: %d %v", stored, err)
	}
	if _, _, err := store.Create(ctx, strings.ToUpper(name), "", "operator"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("second active key of one site: %v", err)
	}
	active, err := store.Active(ctx)
	if err != nil || active[Hash(raw)] != name {
		t.Fatalf("active: %v %v", active[Hash(raw)], err)
	}
	if _, err := store.Revoke(ctx, key.ID, "auditor"); err != nil {
		t.Fatal(err)
	}
	again, err := store.Revoke(ctx, key.ID, "someone-else")
	if err != nil || again.Status != StatusRevoked || again.RevokedBy == nil || *again.RevokedBy != "auditor" {
		t.Fatalf("revoking twice must keep the first revocation: %+v %v", again, err)
	}
	if active, _ := store.Active(ctx); active[Hash(raw)] != "" {
		t.Fatal("a revoked key is still active")
	}
	if _, _, err := store.Create(ctx, name, "", "operator"); err != nil {
		t.Fatalf("after revocation the site gets a new key: %v", err)
	}
	if _, err := store.Revoke(ctx, uuid.New(), "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown key: %v", err)
	}
}
