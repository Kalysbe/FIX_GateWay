package siteapi

import (
	"context"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"
)

// StatsInterval is how often the per-site request summary is logged. A line
// per request would be ~86 400 lines a day per site polling every second; the
// server is short of disk, so the log keeps one line per site per minute.
const StatsInterval = time.Minute

// deniedSite counts requests without a valid key.
const deniedSite = "-"

type siteStats struct {
	requests int
	byStatus map[int]int
	lastAddr string
}

type requestStats struct {
	mu    sync.Mutex
	sites map[string]*siteStats
}

func (r *requestStats) add(site string, status int, addr string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sites == nil {
		r.sites = map[string]*siteStats{}
	}
	s := r.sites[site]
	if s == nil {
		s = &siteStats{byStatus: map[int]int{}}
		r.sites[site] = s
	}
	s.requests++
	s.byStatus[status]++
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	s.lastAddr = addr
}

func (r *requestStats) take() map[string]*siteStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.sites
	r.sites = nil
	return out
}

// RunStats logs, every interval until ctx ends, one line per website that
// made requests: their number, by HTTP status, and the last client address.
// Requests without a valid key are logged as site "-".
func (s *Server) RunStats(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.logStats()
			return
		case <-t.C:
			s.logStats()
		}
	}
}

func (s *Server) logStats() {
	sites := s.stats.take()
	names := make([]string, 0, len(sites))
	for name := range sites {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		st := sites[name]
		codes := make(map[string]int, len(st.byStatus))
		for code, n := range st.byStatus {
			codes[http.StatusText(code)] += n
		}
		if name == deniedSite {
			s.log.Warn("site requests without a valid key", "requests", st.requests, "last_addr", st.lastAddr)
			continue
		}
		s.log.Info("site requests", "site", name, "requests", st.requests, "status", codes, "last_addr", st.lastAddr)
	}
}

// statusRecorder keeps the status a handler answered with.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}
