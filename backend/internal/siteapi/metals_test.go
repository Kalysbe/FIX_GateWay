package siteapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestMetalQuotesAnswerTheDayAndRows(t *testing.T) {
	row := json.RawMessage(`{"SecCode":"KA011280426","SecShortName":"Сертификат ЗС Кыргызалтын, 1 гр","SecFullName":"Сертификат золотого слитка Кыргызалтын,1 гр","OfferQty":null,"OfferPrice":null,"BidQty":1.00000000,"BidPrice":10000.00000000}`)
	store := &fakeStore{metals: []json.RawMessage{row}}
	s := New(store, legacyKeys(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	// 19:30 UTC is already the next day in Bishkek (UTC+6).
	now := time.Date(2026, 12, 7, 19, 30, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	h := s.Handler()
	auth := map[string]string{"X-API-Key": testKey}

	if w := get(t, h, "/api/v1/metals/quotes", nil); w.Code != 401 {
		t.Fatalf("without a key: %d", w.Code)
	}
	w := get(t, h, "/api/v1/metals/quotes", auth)
	want := `{"data":[` + string(row) + `],"date":"08.12.2026","message":"ok","success":true,"total":1}`
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if store.class != "QME_MTL" || store.state != "Активна" {
		t.Fatalf("filter: %q %q", store.class, store.state)
	}
	get(t, h, "/api/v1/quotes", auth)
	get(t, h, "/api/v1/metals/quotes", auth)
	if store.calls != 2 {
		t.Fatalf("metals and quotes are cached apart, each for a second: %d reads", store.calls)
	}
}

func TestMetalQuotesReportOutage(t *testing.T) {
	h := New(&fakeStore{err: errors.New("down")}, legacyKeys(t), slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
	w := get(t, h, "/api/v1/metals/quotes", map[string]string{"X-API-Key": testKey})
	if w.Code != 503 || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
