package siteapi

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSwaggerServedWithoutKey(t *testing.T) {
	h := New(&fakeStore{}, legacyKeys(t), slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
	for url, want := range map[string]string{
		"/swagger":                           `src="/docs/swagger/init.js"`,
		"/docs/swagger/init.js":              `url: "/api/openapi.yaml"`,
		"/docs/swagger/swagger-ui-bundle.js": "SwaggerUIBundle",
		"/docs/swagger/swagger-ui.css":       ".swagger-ui",
		"/docs/logo_KSE.png":                 "PNG",
		"/docs/kse-favicon.png":              "PNG",
		"/api/openapi.yaml":                  "Site API",
	} {
		w := get(t, h, url, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d, want 200 with %q", url, w.Code, want)
		}
	}
	if w := get(t, h, "/", nil); w.Code != 302 || w.Header().Get("Location") != "/swagger" {
		t.Errorf("/: %d %q, want redirect to /swagger", w.Code, w.Header().Get("Location"))
	}
	if w := get(t, h, "/docs/swagger/../../etc/passwd", nil); w.Code == 200 {
		t.Error("path outside the asset list served")
	}
}

// The spec describes exactly the methods the service has and never names
// participants' columns.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	body, err := swaggerFiles.ReadFile("swagger/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths      map[string]map[string]any `yaml:"paths"`
		Components struct {
			SecuritySchemes map[string]any `yaml:"securitySchemes"`
			Schemas         map[string]struct {
				Properties map[string]any `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(body, &spec); err != nil {
		t.Fatalf("openapi.yaml: %v", err)
	}
	want := map[string]bool{"/health": true, "/api/v1/quotes": true, "/api/v1/metals/quotes": true}
	for p := range spec.Paths {
		if !want[p] {
			t.Errorf("spec has %s, the service does not", p)
		}
		delete(want, p)
	}
	for p := range want {
		t.Errorf("%s missing from the spec", p)
	}
	if s := spec.Components.SecuritySchemes; len(s) != 1 || s["apiKey"] == nil {
		t.Errorf("security schemes = %v, want only apiKey (X-API-Key)", s)
	}
	metal := spec.Components.Schemas["MetalQuote"].Properties
	for _, f := range []string{"SecCode", "SecShortName", "SecFullName", "OfferQty", "OfferPrice", "BidQty", "BidPrice"} {
		if metal[f] == nil {
			t.Errorf("MetalQuote.%s missing", f)
		}
	}
	if len(metal) != 7 {
		t.Errorf("MetalQuote fields = %v", metal)
	}
	quote := spec.Components.Schemas["Quote"].Properties
	want = map[string]bool{"SecCode": true, "SecShortName": true, "SecFullName": true, "Operation": true, "Qty": true, "Price": true, "Value": true}
	if len(quote) != len(want) {
		t.Errorf("Quote fields = %v, want %v", quote, want)
	}
	for f := range want {
		if quote[f] == nil {
			t.Errorf("Quote.%s missing", f)
		}
	}
}
