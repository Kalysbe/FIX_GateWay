package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fix-gateway/backend/internal/config"
	"github.com/fix-gateway/backend/internal/sitekeys"
	"github.com/google/uuid"
)

type fakeSiteKeys struct {
	keys      []sitekeys.Key
	createErr error
	by        string
}

func (f *fakeSiteKeys) List(context.Context) ([]sitekeys.Key, error) { return f.keys, nil }

func (f *fakeSiteKeys) Create(_ context.Context, name, desc, by string) (sitekeys.Key, string, error) {
	if f.createErr != nil {
		return sitekeys.Key{}, "", f.createErr
	}
	f.by = by
	k := sitekeys.Key{ID: uuid.New(), Name: name, Description: desc, KeyPrefix: "kse_site_0123abcd", Status: sitekeys.StatusActive, CreatedBy: by}
	f.keys = append(f.keys, k)
	return k, "kse_site_0123abcd-secret", nil
}

func (f *fakeSiteKeys) Revoke(_ context.Context, id uuid.UUID, by string) (sitekeys.Key, error) {
	for i := range f.keys {
		if f.keys[i].ID == id {
			f.keys[i].Status, f.by = sitekeys.StatusRevoked, by
			return f.keys[i], nil
		}
	}
	return sitekeys.Key{}, sitekeys.ErrNotFound
}

func adminRequest(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r.WithContext(context.WithValue(r.Context(), ctxAdmin, AdminPrincipal{UserID: uuid.NewString(), Username: "operator", RoleCode: "ADMIN"}))
}

func TestSiteKeysIssueListRevoke(t *testing.T) {
	s := NewServer(config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	store := &fakeSiteKeys{}
	s.SetSiteKeys(store)

	w := httptest.NewRecorder()
	s.createSiteKey(w, adminRequest("POST", "/api/v1/admin/site-keys", `{"name":"kse.kg","description":"Сайт биржи"}`))
	var created struct {
		SiteKey sitekeys.Key `json:"site_key"`
		Key     string       `json:"key"`
	}
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &created) != nil || created.Key == "" || created.SiteKey.Name != "kse.kg" {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	if store.by != "operator" {
		t.Errorf("issued by %q, want the signed-in operator", store.by)
	}

	w = httptest.NewRecorder()
	s.listSiteKeys(w, adminRequest("GET", "/api/v1/admin/site-keys", ""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"kse.kg"`) || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("list must name the site and never carry the key: %d %s", w.Code, w.Body.String())
	}

	req := adminRequest("POST", "/api/v1/admin/site-keys/"+created.SiteKey.ID.String()+"/revoke", "")
	req.SetPathValue("id", created.SiteKey.ID.String())
	w = httptest.NewRecorder()
	s.revokeSiteKey(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"REVOKED"`) {
		t.Fatalf("revoke: %d %s", w.Code, w.Body.String())
	}

	req = adminRequest("POST", "/", "")
	req.SetPathValue("id", uuid.NewString())
	w = httptest.NewRecorder()
	s.revokeSiteKey(w, req)
	if w.Code != 404 {
		t.Errorf("unknown key: %d, want 404", w.Code)
	}
}

func TestSiteKeysRejectBadNameAndTakenName(t *testing.T) {
	s := NewServer(config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	for err, want := range map[error]int{sitekeys.ErrInvalidName: 400, sitekeys.ErrNameTaken: 409} {
		s.SetSiteKeys(&fakeSiteKeys{createErr: err})
		w := httptest.NewRecorder()
		s.createSiteKey(w, adminRequest("POST", "/", `{"name":"x"}`))
		if w.Code != want {
			t.Errorf("%v: %d, want %d", err, w.Code, want)
		}
	}
}

// Issuing and revoking need a writing role; the list is for every role.
func TestSiteKeyRoutesNeedAnAdmin(t *testing.T) {
	s := NewServer(config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	s.SetSiteKeys(&fakeSiteKeys{})
	h := s.Handler()
	for _, r := range []*http.Request{
		httptest.NewRequest("GET", "/api/v1/admin/site-keys", nil),
		httptest.NewRequest("POST", "/api/v1/admin/site-keys", strings.NewReader(`{"name":"x"}`)),
		httptest.NewRequest("POST", "/api/v1/admin/site-keys/"+uuid.NewString()+"/revoke", nil),
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: %d", r.Method, r.URL.Path, w.Code)
		}
	}
}
