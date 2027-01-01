package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/everything-dies/mechanization-takes-command/platform/host"
	"github.com/everything-dies/mechanization-takes-command/platform/jwtauth"
)

func TestStandaloneRefusesProdEnvironment(t *testing.T) {
	t.Setenv("SC_ENVIRONMENT", "prod")
	if _, err := startStandalone(t.Context()); err == nil {
		t.Fatal("expected standalone startup to refuse SC_ENVIRONMENT=prod")
	}
}

func TestStandaloneJWKSAndDevTokenVerifyWithMTC(t *testing.T) {
	t.Setenv("SC_ENVIRONMENT", "")
	t.Setenv("SC_DATABASE_URL", "postgres://service_contracts_app:pass@localhost:5432/notes?sslmode=disable")
	t.Setenv("SC_JWKS_URL", "")
	t.Setenv("SC_JWT_ISSUER", "")
	t.Setenv("SC_JWT_AUDIENCE", "")

	rt, err := startStandalone(t.Context())
	if err != nil {
		t.Fatalf("startStandalone: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close(context.Background()) })

	if _, envErr := host.FromEnv(); envErr != nil {
		t.Fatalf("host.FromEnv after startStandalone: %v", envErr)
	}

	handler := wrapPublicRoutes(http.NotFoundHandler(), rt)

	// 1. GET / returns landing JSON
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mtc-starter"`) {
		t.Fatalf("GET / returned %d %s", rec.Code, rec.Body.String())
	}

	// 2. POST /dev/token mints a valid RS256 token verified by mtc's real jwtauth
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/dev/token", strings.NewReader(`{"tenant":"acme"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /dev/token returned %d %s", rec.Code, rec.Body.String())
	}
	var tokenResp struct {
		Tenant      string `json:"tenant"`
		AccessToken string `json:"access_token"`
	}
	if decErr := json.Unmarshal(rec.Body.Bytes(), &tokenResp); decErr != nil {
		t.Fatalf("decode token response: %v", decErr)
	}
	if tokenResp.Tenant != "acme" || tokenResp.AccessToken == "" {
		t.Fatalf("unexpected token response: %+v", tokenResp)
	}

	tokens, err := jwtauth.New(t.Context(), rt.jwksURL, rt.issuer, rt.audience)
	if err != nil {
		t.Fatalf("jwtauth.New: %v", err)
	}
	identity, err := tokens.Verify(t.Context(), tokenResp.AccessToken)
	if err != nil {
		t.Fatalf("tokens.Verify failed: %v", err)
	}
	if identity.Tenant != "acme" || len(identity.Grants["acme"]) != 2 {
		t.Fatalf("unexpected verified identity: %+v", identity)
	}

	// 3. Unknown tenant rejected with 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/dev/token", strings.NewReader(`{"tenant":"unknown"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown tenant returned %d, want 400", rec.Code)
	}
}

func TestInitTracingNoOpWhenUnset(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	shutdown, err := initTracing(t.Context(), "mtc-starter", "test")
	if err != nil {
		t.Fatalf("initTracing: %v", err)
	}
	if err := shutdown(t.Context()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
