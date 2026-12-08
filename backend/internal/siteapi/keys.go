package siteapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

// MinKeyLength keeps the legacy SITEAPI_KEY out of guessing range.
const MinKeyLength = 32

// LegacySiteName names SITEAPI_KEY, the single key from before the console
// managed site keys (поручение пользователя 07.12.2026).
const LegacySiteName = "site"

// KeyRefresh is how often the active keys are read from the gateway database:
// a key issued or revoked in the console takes effect within this time.
const KeyRefresh = 5 * time.Second

// KeySource reads the active website keys: SHA-256 of a key → website name.
type KeySource func(ctx context.Context) (map[[32]byte]string, error)

// KeySet are the websites admitted now: the keys issued in the console and,
// while it is set, the legacy SITEAPI_KEY.
type KeySet struct {
	legacy map[[32]byte]string

	mu     sync.RWMutex
	issued map[[32]byte]string
	loaded bool
}

// NewKeySet starts with the legacy key only; it may be empty.
func NewKeySet(legacyKey string) (*KeySet, error) {
	k := &KeySet{legacy: map[[32]byte]string{}, issued: map[[32]byte]string{}}
	if legacyKey = strings.TrimSpace(legacyKey); legacyKey != "" {
		if len(legacyKey) < MinKeyLength {
			return nil, fmt.Errorf("SITEAPI_KEY must be at least %d characters", MinKeyLength)
		}
		k.legacy[sha256.Sum256([]byte(legacyKey))] = LegacySiteName
	}
	return k, nil
}

// Refresh replaces the issued keys with what src reads now. On an error the
// keys read last stay: a database outage does not lock the websites out.
func (k *KeySet) Refresh(ctx context.Context, src KeySource) error {
	keys, err := src(ctx)
	if err != nil {
		return err
	}
	if keys == nil {
		return errors.New("no keys read")
	}
	k.mu.Lock()
	k.issued, k.loaded = keys, true
	k.mu.Unlock()
	return nil
}

// Run refreshes the keys every interval until ctx ends, logging when the set
// of websites changes and when the database cannot be read.
func (k *KeySet) Run(ctx context.Context, src KeySource, interval time.Duration, log *slog.Logger) {
	last := ""
	failing := false
	refresh := func() {
		c, cancel := context.WithTimeout(ctx, interval)
		err := k.Refresh(c, src)
		cancel()
		if err != nil {
			if !failing && ctx.Err() == nil {
				log.Warn("site keys read failed; keeping the keys read last", "error", err)
			}
			failing = true
			return
		}
		if failing {
			log.Info("site keys read again")
		}
		failing = false
		if names := strings.Join(k.Names(), ","); names != last {
			log.Info("website keys loaded", "sites", k.Names())
			last = names
		}
	}
	refresh()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			refresh()
		}
	}
}

// Names lists the websites admitted now; keys are never logged.
func (k *KeySet) Names() []string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	seen := map[string]bool{}
	out := []string{}
	for _, m := range []map[[32]byte]string{k.issued, k.legacy} {
		for _, name := range m {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// match finds the website of a key by its SHA-256, the only form the gateway
// database keeps.
func (k *KeySet) match(raw string) (string, bool) {
	h := sha256.Sum256([]byte(raw))
	k.mu.RLock()
	defer k.mu.RUnlock()
	if name, ok := k.issued[h]; ok {
		return name, true
	}
	name, ok := k.legacy[h]
	return name, ok
}

type siteNameKey struct{}

// SiteName is the website that made the request, after auth.
func SiteName(ctx context.Context) string {
	name, _ := ctx.Value(siteNameKey{}).(string)
	return name
}
