// Package siteapi is the REST API of the exchange website: public market data
// read from the QUIK database, without participants. It is a service of its
// own, apart from the trading gateway (поручение пользователя 04.12.2026).
package siteapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ActiveOrderState is the QUIK Orders State of an order still in the book.
const ActiveOrderState = "Активна"

// cacheTTL: the site's visitors share one database read per second.
const cacheTTL = time.Second

// maxCacheEntries bounds the cache: a key is one SecCode filter.
const maxCacheEntries = 1000

var secCodePattern = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,32}$`)

// Store reads the QUIK database.
type Store interface {
	ListSiteQuotes(ctx context.Context, activeState, secCode string) ([]json.RawMessage, error)
}

type cached struct {
	at   time.Time
	rows []json.RawMessage
}

type Server struct {
	store Store
	key   []byte
	log   *slog.Logger
	now   func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

// New builds the server; key is the secret the website sends.
func New(store Store, key string, log *slog.Logger) *Server {
	return &Server{store: store, key: []byte(key), log: log, now: time.Now, cache: map[string]cached{}}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "ok"})
	})
	mux.Handle("GET /api/v1/quotes", s.auth(http.HandlerFunc(s.listQuotes)))
	registerSwagger(mux)
	return mux
}

// auth admits the website by its key: Authorization: Bearer <key> or X-API-Key.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if got == "" {
			if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
				got = strings.TrimSpace(h[7:])
			}
		}
		if got == "" || subtle.ConstantTimeCompare([]byte(got), s.key) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// listQuotes serves GET /api/v1/quotes[?symbol=SecCode]: today's active
// orders of every firm, each SecCode, Qty, Price, Value.
func (s *Server) listQuotes(w http.ResponseWriter, r *http.Request) {
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if symbol != "" && !secCodePattern.MatchString(symbol) {
		writeError(w, http.StatusBadRequest, "symbol: up to 32 Latin letters, digits, _ . -")
		return
	}
	rows, err := s.quotes(r.Context(), symbol)
	if err != nil {
		s.log.Warn("quotes read failed", "error", err)
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "quotes unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "ok", "total": len(rows), "data": rows})
}

func (s *Server) quotes(ctx context.Context, symbol string) ([]json.RawMessage, error) {
	now := s.now()
	s.mu.Lock()
	if c, ok := s.cache[symbol]; ok && now.Sub(c.at) < cacheTTL {
		s.mu.Unlock()
		return c.rows, nil
	}
	s.mu.Unlock()
	rows, err := s.store.ListSiteQuotes(ctx, ActiveOrderState, symbol)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if len(s.cache) >= maxCacheEntries {
		s.cache = map[string]cached{}
	}
	s.cache[symbol] = cached{at: now, rows: rows}
	s.mu.Unlock()
	return rows, nil
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"success": false, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
