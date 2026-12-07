package siteapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testKey = "0123456789abcdef0123456789abcdef"

type fakeStore struct {
	calls  int
	state  string
	symbol string
	class  string
	rows   []json.RawMessage
	metals []json.RawMessage
	err    error
}

func (f *fakeStore) ListSiteMetalQuotes(_ context.Context, class, state string) ([]json.RawMessage, error) {
	f.calls++
	f.class, f.state = class, state
	return f.metals, f.err
}

func (f *fakeStore) ListSiteQuotes(_ context.Context, state, symbol string) ([]json.RawMessage, error) {
	f.calls++
	f.state, f.symbol = state, symbol
	return f.rows, f.err
}

func get(t *testing.T, h http.Handler, path string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestQuotesNeedTheKey(t *testing.T) {
	s := New(&fakeStore{}, legacyKeys(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := s.Handler()
	// The key is taken only from X-API-Key, never from Authorization: Bearer.
	for _, header := range []map[string]string{nil, {"X-API-Key": "wrong"}, {"Authorization": "Bearer " + testKey}} {
		if w := get(t, h, "/api/v1/quotes", header); w.Code != 401 {
			t.Fatalf("%v: %d", header, w.Code)
		}
	}
	if w := get(t, h, "/api/v1/quotes", map[string]string{"X-API-Key": testKey}); w.Code != 200 {
		t.Fatalf("X-API-Key: %d", w.Code)
	}
	if w := get(t, h, "/health", nil); w.Code != 200 {
		t.Fatal("health needs no key", w.Code)
	}
}

func TestQuotesAnswerRowsAsReadAndCacheThemForASecond(t *testing.T) {
	row := json.RawMessage(`{"SecCode":"GBA02270915","Qty":1.00000000,"Price":95.00000000,"Value":95.00000000}`)
	store := &fakeStore{rows: []json.RawMessage{row}}
	s := New(store, legacyKeys(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	h := s.Handler()
	auth := map[string]string{"X-API-Key": testKey}

	w := get(t, h, "/api/v1/quotes?symbol=GBA02270915", auth)
	want := `{"data":[{"SecCode":"GBA02270915","Qty":1.00000000,"Price":95.00000000,"Value":95.00000000}],"message":"ok","success":true,"total":1}`
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if store.state != "Активна" || store.symbol != "GBA02270915" {
		t.Fatalf("filter: %q %q", store.state, store.symbol)
	}
	get(t, h, "/api/v1/quotes?symbol=GBA02270915", auth)
	if store.calls != 1 {
		t.Fatal("a second read within a second must come from the cache", store.calls)
	}
	now = now.Add(time.Second)
	get(t, h, "/api/v1/quotes?symbol=GBA02270915", auth)
	if store.calls != 2 {
		t.Fatal("the cache must expire after a second", store.calls)
	}
}

func TestQuotesRejectBadSymbolAndReportOutage(t *testing.T) {
	store := &fakeStore{err: errors.New("down")}
	h := New(store, legacyKeys(t), slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
	auth := map[string]string{"X-API-Key": testKey}
	if w := get(t, h, "/api/v1/quotes?symbol=x'--", auth); w.Code != 400 || store.calls != 0 {
		t.Fatal("bad symbol", w.Code, store.calls)
	}
	w := get(t, h, "/api/v1/quotes", auth)
	if w.Code != 503 || w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), `"success":false`) {
		t.Fatal("outage", w.Code, w.Body.String())
	}
}
