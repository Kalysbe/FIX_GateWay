package siteapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func legacyKeys(t *testing.T) *KeySet {
	t.Helper()
	k, err := NewKeySet(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestLegacyKeyMustBeLong(t *testing.T) {
	if _, err := NewKeySet("short"); err == nil {
		t.Fatal("a short SITEAPI_KEY must be refused")
	}
	k, err := NewKeySet("")
	if err != nil || len(k.Names()) != 0 {
		t.Fatalf("no legacy key: %v %v", k.Names(), err)
	}
}

// Keys issued in the console admit their website by name; a revoked key stops
// at the next refresh; a database outage keeps the keys read last.
func TestIssuedKeysRefreshFromTheDatabase(t *testing.T) {
	const kseKey, partnerKey = "kse_site_0123456789abcdef0123456789abcdef", "kse_site_fedcba9876543210fedcba9876543210"
	db := map[[32]byte]string{sha256.Sum256([]byte(kseKey)): "kse.kg", sha256.Sum256([]byte(partnerKey)): "partner"}
	var dbErr error
	src := func(context.Context) (map[[32]byte]string, error) {
		if dbErr != nil {
			return nil, dbErr
		}
		out := map[[32]byte]string{}
		for h, n := range db {
			out[h] = n
		}
		return out, nil
	}
	keys := legacyKeys(t)
	if err := keys.Refresh(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	h := New(&fakeStore{}, keys, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
	for key, want := range map[string]int{kseKey: 200, partnerKey: 200, testKey: 200, "kse_site_unknown0000000000000000000000000": 401} {
		if w := get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": key}); w.Code != want {
			t.Errorf("key %s…: %d, want %d", key[:12], w.Code, want)
		}
	}
	if got := strings.Join(keys.Names(), ","); got != "kse.kg,partner,site" {
		t.Errorf("names = %s", got)
	}

	delete(db, sha256.Sum256([]byte(partnerKey)))
	_ = keys.Refresh(context.Background(), src)
	if w := get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": partnerKey}); w.Code != 401 {
		t.Errorf("revoked key: %d, want 401", w.Code)
	}

	dbErr = errors.New("gateway database down")
	if err := keys.Refresh(context.Background(), src); err == nil {
		t.Fatal("refresh must report the outage")
	}
	if w := get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": kseKey}); w.Code != 200 {
		t.Errorf("an outage must keep the keys read last: %d", w.Code)
	}
}

// The summary names each website and its answers; keys never reach the log.
func TestStatsLogSitesWithoutKeys(t *testing.T) {
	var buf bytes.Buffer
	s := New(&fakeStore{}, legacyKeys(t), slog.New(slog.NewTextHandler(&buf, nil)))
	h := s.Handler()
	get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": testKey})
	get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": testKey})
	get(t, h, "/api/v1/quotes?symbol=x'", map[string]string{"X-API-Key": testKey})
	get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": "wrong"})
	s.logStats()
	out := buf.String()
	for _, want := range []string{"site=site requests=3", "OK:2", "Bad Request:1", "without a valid key", "requests=1"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, testKey) || strings.Contains(out, "wrong") {
		t.Error("a key reached the log")
	}
	buf.Reset()
	s.logStats()
	if buf.Len() != 0 {
		t.Error("an idle minute must log nothing")
	}
}
