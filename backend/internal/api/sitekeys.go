package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/fix-gateway/backend/internal/sitekeys"
	"github.com/google/uuid"
)

// Keys of the exchange websites to the site API, managed in the console
// (поручение пользователя 07.12.2026). The gateway only issues and revokes
// them; siteapi checks them.
type siteKeyStore interface {
	List(ctx context.Context) ([]sitekeys.Key, error)
	Create(ctx context.Context, name, description, createdBy string) (sitekeys.Key, string, error)
	Revoke(ctx context.Context, id uuid.UUID, revokedBy string) (sitekeys.Key, error)
}

func (s *Server) SetSiteKeys(store siteKeyStore) { s.siteKeys = store }

func (s *Server) listSiteKeys(w http.ResponseWriter, r *http.Request) {
	if s.siteKeys == nil {
		writeErr(w, http.StatusServiceUnavailable, "site keys are not configured")
		return
	}
	keys, err := s.siteKeys.List(r.Context())
	if err != nil {
		s.writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_keys": keys})
}

// createSiteKey issues a key; the key itself is in this answer only.
func (s *Server) createSiteKey(w http.ResponseWriter, r *http.Request) {
	if s.siteKeys == nil {
		writeErr(w, http.StatusServiceUnavailable, "site keys are not configured")
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	admin, _ := AdminFromContext(r.Context())
	key, raw, err := s.siteKeys.Create(r.Context(), req.Name, req.Description, admin.Username)
	switch {
	case errors.Is(err, sitekeys.ErrInvalidName), errors.Is(err, sitekeys.ErrInvalidDesc):
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, sitekeys.ErrNameTaken):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		s.writeInternal(w, err)
		return
	}
	s.writeAdminAudit(r, "SITE_KEY_CREATED", "site_key", key.ID.String(), nil, nil,
		map[string]any{"name": key.Name, "description": key.Description, "key_prefix": key.KeyPrefix})
	writeJSON(w, http.StatusCreated, map[string]any{"site_key": key, "key": raw})
}

// revokeSiteKey stops a key: siteapi refuses it within its key refresh.
func (s *Server) revokeSiteKey(w http.ResponseWriter, r *http.Request) {
	if s.siteKeys == nil {
		writeErr(w, http.StatusServiceUnavailable, "site keys are not configured")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	admin, _ := AdminFromContext(r.Context())
	key, err := s.siteKeys.Revoke(r.Context(), id, admin.Username)
	if errors.Is(err, sitekeys.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		s.writeInternal(w, err)
		return
	}
	s.writeAdminAudit(r, "SITE_KEY_REVOKED", "site_key", key.ID.String(), nil, nil,
		map[string]any{"name": key.Name, "key_prefix": key.KeyPrefix})
	writeJSON(w, http.StatusOK, map[string]any{"site_key": key})
}
