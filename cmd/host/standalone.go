package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	notes "github.com/everything-dies/mtc-starter"
)

const (
	standaloneIssuer   = "mtc-starter-demo"
	standaloneAudience = "mtc-starter"
	standaloneKeyID    = "starter-dev-1"
)

func isStandalone() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("MTC_STARTER_STANDALONE")))
	return v == "1" || v == "true" || v == "yes"
}

type standaloneRuntime struct {
	key      *rsa.PrivateKey
	issuer   string
	audience string
	jwksURL  string
	shutdown func(context.Context) error
}

func (s *standaloneRuntime) Close(ctx context.Context) error {
	if s == nil || s.shutdown == nil {
		return nil
	}
	return s.shutdown(ctx)
}

func (s *standaloneRuntime) MintToken(tenant, user string) (string, error) {
	if tenant == "" {
		tenant = "acme"
	}
	if user == "" {
		user = "demo-" + tenant
	}
	encode := base64.RawURLEncoding.EncodeToString
	header := encode([]byte(`{"alg":"RS256","typ":"JWT","kid":"` + standaloneKeyID + `"}`))
	now := time.Now().UTC()
	claims, err := json.Marshal(map[string]any{
		"iss":           s.issuer,
		"aud":           s.audience,
		"sub":           user,
		"tenant":        tenant,
		"roles":         []string{"member"},
		"tenant_grants": map[string][]string{tenant: {"read", "write"}},
		"iat":           now.Unix(),
		"exp":           now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	unsigned := header + "." + encode(claims)
	digest := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + encode(sig), nil
}

// startStandalone boots a loopback RS256 JWKS endpoint and populates sensible
// defaults so the starter runs out of the box on Railway or Docker Compose with
// zero external IdP configuration. It refuses to start when SC_ENVIRONMENT=prod.
func startStandalone(ctx context.Context) (*standaloneRuntime, error) {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SC_ENVIRONMENT")), "prod") {
		return nil, errors.New("MTC_STARTER_STANDALONE cannot run when SC_ENVIRONMENT=prod")
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate standalone RSA key: %w", err)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen standalone JWKS loopback: %w", err)
	}

	encode := base64.RawURLEncoding.EncodeToString
	jwksPayload, err := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": standaloneKeyID,
			"n":   encode(key.N.Bytes()),
			"e":   encode(big.NewInt(int64(key.E)).Bytes()),
		}},
	})
	if err != nil {
		_ = ln.Close()
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwksPayload)
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			slog.Warn("standalone JWKS loopback stopped", "error", serveErr)
		}
	}()

	jwksURL := "http://" + ln.Addr().String() + "/.well-known/jwks.json"
	if err := applyStandaloneDefaults(jwksURL); err != nil {
		_ = srv.Shutdown(context.Background())
		return nil, err
	}

	rt := &standaloneRuntime{
		key:      key,
		issuer:   os.Getenv("SC_JWT_ISSUER"),
		audience: os.Getenv("SC_JWT_AUDIENCE"),
		jwksURL:  jwksURL,
		shutdown: srv.Shutdown,
	}
	slog.Warn("standalone demo mode enabled (POST /dev/token active; disable MTC_STARTER_STANDALONE in production)", "jwks", jwksURL)
	return rt, nil
}

func applyStandaloneDefaults(jwksURL string) error {
	listenAddr := ":8080"
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		listenAddr = ":" + port
	}
	defaults := [][2]string{
		{"SC_HOST_NAME", "mtc-starter"},
		{"SC_LISTEN_ADDR", listenAddr},
		{"SC_OPS_ADDR", ":9090"},
		{"SC_REGION", "eu"},
		{"SC_ENVIRONMENT", "staging"},
		{"SC_DRAIN_DELAY", "2s"},
		{"SC_JOB_TIMEOUT", "30s"},
		{"SC_SHUTDOWN_TIMEOUT", "10s"},
		{"SC_JWKS_URL", jwksURL},
		{"SC_JWT_ISSUER", standaloneIssuer},
		{"SC_JWT_AUDIENCE", standaloneAudience},
	}
	for _, kv := range defaults {
		if strings.TrimSpace(os.Getenv(kv[0])) == "" {
			if err := os.Setenv(kv[0], kv[1]); err != nil {
				return fmt.Errorf("set default %s: %w", kv[0], err)
			}
		}
	}
	return nil
}

func wrapPublicRoutes(next http.Handler, standalone *standaloneRuntime) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			writeLandingJSON(w, standalone != nil)
			return
		case r.Method == http.MethodGet && r.URL.Path == "/openapi.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(notes.OpenAPIJSON)
			return
		case standalone != nil && r.Method == http.MethodPost && r.URL.Path == "/dev/token":
			handleDevToken(w, r, standalone)
			return
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func writeLandingJSON(w http.ResponseWriter, demoMode bool) {
	payload := map[string]any{
		"service":   "mtc-starter",
		"framework": "Mechanization Takes Command (mtc)",
		"docs":      "https://mtc.everything-dies.org/",
		"demo_mode": demoMode,
		"endpoints": map[string]string{
			"health":     "GET /readyz",
			"openapi":    "GET /openapi.json",
			"createNote": "POST /notes",
			"getNote":    "GET /notes/{id}",
			"listNotes":  "GET /notes",
		},
	}
	if demoMode {
		payload["demo_tenants"] = []string{"acme", "globex"}
		payload["dev_token"] = "POST /dev/token {\"tenant\":\"acme\"}"
	}
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func handleDevToken(w http.ResponseWriter, r *http.Request, standalone *standaloneRuntime) {
	var body struct {
		Tenant string `json:"tenant"`
		User   string `json:"user"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	}
	tenant := strings.TrimSpace(body.Tenant)
	if tenant == "" {
		tenant = "acme"
	}
	if tenant != "acme" && tenant != "globex" {
		http.Error(w, `{"error":"demo tenant must be 'acme' or 'globex'"}`, http.StatusBadRequest)
		return
	}
	token, err := standalone.MintToken(tenant, strings.TrimSpace(body.User))
	if err != nil {
		http.Error(w, `{"error":"failed to mint token"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tenant":       tenant,
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   3600,
	})
}
