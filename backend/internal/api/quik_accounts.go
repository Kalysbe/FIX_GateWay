package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/fix-gateway/backend/internal/domain"
	"github.com/fix-gateway/backend/internal/quikexport"
)

// Trading accounts and firms come from QUIK quik_export2.public."Trdaccs" and
// public."Firms", served as database rows. A broker sees the accounts of the
// firm of its token (the broker code when the token has none).
type quikRefReader interface {
	ListTradingAccounts(context.Context, string) ([]quikexport.Row, error)
	ListFirms(context.Context) ([]quikexport.Row, error)
	ListClasses(context.Context) ([]quikexport.Row, error)
	ListServedClasses(context.Context) ([]quikexport.Row, error)
	Firm(context.Context, string) (quikexport.Row, error)
	ListSecurities(context.Context, quikexport.SecurityFilter) (quikexport.SecurityPage, error)
	Security(context.Context, string, string) (quikexport.Row, error)
	CountOrdersByDay(context.Context, []string, time.Time) ([]quikexport.OrderDayCount, error)
	ListPositions(context.Context, []string) (quikexport.Positions, error)
	ListPositionTable(context.Context, string, []string) ([]quikexport.Row, error)
}

var errQuikRefsUnavailable = errors.New("QUIK accounts and firms source unavailable")

func (s *Server) writeQuikRefError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, quikexport.ErrFirmNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errOrderFirmScope):
		writeErr(w, http.StatusForbidden, err.Error())
	default:
		if s.log != nil && !errors.Is(err, quikexport.ErrNotConfigured) && !errors.Is(err, errQuikRefsUnavailable) {
			s.log.Error("QUIK Trdaccs/Firms read failed", "error", err)
		}
		writeErr(w, http.StatusServiceUnavailable, errQuikRefsUnavailable.Error())
	}
}

func (s *Server) brokerFirm(r *http.Request) (string, error) {
	b, ok := BrokerFromContext(r.Context())
	if !ok {
		return "", errOrderFirmScope
	}
	tok, _ := TokenFromContext(r.Context())
	firm := quikexport.BrokerOrderFirm(b.Code, tok.QuikFirm)
	if firm == "" {
		return "", errOrderFirmScope
	}
	return firm, nil
}

func (s *Server) listBrokerAccounts(w http.ResponseWriter, r *http.Request) {
	firm, err := s.brokerFirm(r)
	if err == nil && s.quikRefs == nil {
		err = errQuikRefsUnavailable
	}
	var rows []quikexport.Row
	if err == nil {
		rows, err = s.quikRefs.ListTradingAccounts(r.Context(), firm)
	}
	if err != nil {
		s.writeQuikRefError(w, err)
		return
	}
	writeQuikJSON(w, rows)
}

// getBrokerToken describes the calling token: its own settings, its broker and
// the QUIK Firms row of its firm as is (null when Firms has no such firm).
func (s *Server) getBrokerToken(w http.ResponseWriter, r *http.Request) {
	b, _ := BrokerFromContext(r.Context())
	tok, _ := TokenFromContext(r.Context())
	firm, err := s.brokerFirm(r)
	if err == nil && s.quikRefs == nil {
		err = errQuikRefsUnavailable
	}
	var row quikexport.Row
	if err == nil {
		row, err = s.quikRefs.Firm(r.Context(), firm)
		if errors.Is(err, quikexport.ErrFirmNotFound) {
			row, err = quikexport.Row{}, nil
		}
	}
	if err != nil {
		s.writeQuikRefError(w, err)
		return
	}
	permissions := tok.Permissions
	if permissions == nil {
		permissions = []string{}
	}
	writeQuikJSON(w, map[string]any{
		"token": map[string]any{
			"id":           tok.ID,
			"name":         tok.Name,
			"description":  tok.Description,
			"token_prefix": tok.TokenPrefix,
			"status":       tok.Status,
			"permissions":  permissions,
			"firm_id":      firm,
			"expires_at":   tok.ExpiresAt,
			"created_at":   tok.CreatedAt,
			"last_used_at": tok.LastUsedAt,
		},
		"broker": map[string]any{"code": b.Code, "name": b.Name, "status": b.Status},
		"firm":   row,
	})
}

// brokerFirms lists the firms the broker's active tokens trade for.
func (s *Server) brokerFirms(ctx context.Context, b domain.Broker) ([]string, error) {
	tokens, err := s.brokers.ListTokens(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	firmSet := map[string]bool{}
	for _, t := range tokens {
		if t.RevokedAt == nil {
			if firm := quikexport.BrokerOrderFirm(b.Code, t.QuikFirm); firm != "" {
				firmSet[firm] = true
			}
		}
	}
	firms := make([]string, 0, len(firmSet))
	for firm := range firmSet {
		firms = append(firms, firm)
	}
	sort.Strings(firms)
	return firms, nil
}

// listAccounts shows an admin the Trdaccs rows of the firms the broker's
// active tokens trade for.
func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	b, err := s.brokers.GetBroker(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	firms, err := s.brokerFirms(r.Context(), b)
	if err != nil {
		s.writeInternal(w, err)
		return
	}
	if s.quikRefs == nil {
		s.writeQuikRefError(w, errQuikRefsUnavailable)
		return
	}
	rows := []quikexport.Row{}
	for _, firm := range firms {
		list, err := s.quikRefs.ListTradingAccounts(r.Context(), firm)
		if err != nil {
			s.writeQuikRefError(w, err)
			return
		}
		rows = append(rows, list...)
	}
	w.Header().Set("X-Firms", strings.Join(firms, ","))
	writeQuikJSON(w, rows)
}

func (s *Server) listQuikFirms(w http.ResponseWriter, r *http.Request) {
	if s.quikRefs == nil {
		s.writeQuikRefError(w, errQuikRefsUnavailable)
		return
	}
	rows, err := s.quikRefs.ListFirms(r.Context())
	if err != nil {
		s.writeQuikRefError(w, err)
		return
	}
	writeQuikJSON(w, rows)
}

// listQuikClasses serves ClassCode and ClassName of QUIK Classes, from which
// administrators choose the served classes; the choice does not limit this list.
func (s *Server) listQuikClasses(w http.ResponseWriter, r *http.Request) {
	if s.quikRefs == nil {
		s.writeQuikRefError(w, errQuikRefsUnavailable)
		return
	}
	rows, err := s.quikRefs.ListClasses(r.Context())
	if err != nil {
		s.writeQuikRefError(w, err)
		return
	}
	writeQuikJSON(w, rows)
}

// listBrokerClasses serves brokers the classes they may trade and read: the
// administrator-chosen ones (every class when none is chosen), ClassCode and
// ClassName from QUIK Classes.
func (s *Server) listBrokerClasses(w http.ResponseWriter, r *http.Request) {
	if s.quikRefs == nil {
		s.writeQuikRefError(w, errQuikRefsUnavailable)
		return
	}
	rows, err := s.quikRefs.ListServedClasses(r.Context())
	if err != nil {
		s.writeQuikRefError(w, err)
		return
	}
	writeQuikJSON(w, rows)
}

// checkTokenFirm accepts only a firm present in QUIK Firms (FIX tag 5018).
// It writes the response and returns false when the firm is not acceptable.
func (s *Server) checkTokenFirm(w http.ResponseWriter, r *http.Request, firm string) bool {
	firm = strings.TrimSpace(firm)
	if firm == "" {
		writeErr(w, http.StatusBadRequest, "quik_firm is required (код фирмы → FIX tag 5018)")
		return false
	}
	if s.quikRefs == nil {
		s.writeQuikRefError(w, errQuikRefsUnavailable)
		return false
	}
	if _, err := s.quikRefs.Firm(r.Context(), firm); err != nil {
		if errors.Is(err, quikexport.ErrFirmNotFound) {
			writeErr(w, http.StatusBadRequest, "quik_firm "+strconv.Quote(firm)+" не найден в QUIK Firms")
		} else {
			s.writeQuikRefError(w, err)
		}
		return false
	}
	return true
}
