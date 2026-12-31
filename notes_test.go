package notes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/platform/fake"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
	"github.com/everything-dies/mechanization-takes-command/platform/storetest"
	"github.com/everything-dies/mtc-starter/service"
)

var migrations = os.DirFS("store/migrations")

func TestMain(m *testing.M) { storetest.Run(m, migrations) }

func TestMultiTenantNotesForceRLS(t *testing.T) {
	ctx := t.Context()
	pool := storetest.New(t, `INSERT INTO public.tenants (id, name, region)
		VALUES ('acme', 'Acme Corp', 'eu'), ('globex', 'Globex Corp', 'eu')`)

	var version, postgis string
	if err := pool.QueryRow(ctx, "SELECT current_setting('server_version'), postgis_lib_version()").Scan(&version, &postgis); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(version, "17.") || !strings.HasPrefix(postgis, "3.5.") {
		t.Fatalf("unexpected PostgreSQL %s, PostGIS %s", version, postgis)
	}

	db := postgres.New(pool, postgres.WithMigrations(migrations))
	svc, err := service.NewService(platform.Dependencies{
		Store:  db,
		Clock:  fake.NewClock(),
		Logger: &fake.Logger{},
		Tokens: fake.Tokens{
			"acme-token":   {UserID: "alice", Tenant: "acme", Grants: map[string][]string{"acme": {"read", "write"}}},
			"globex-token": {UserID: "bob", Tenant: "globex", Grants: map[string][]string{"globex": {"read", "write"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if startErr := svc.Start(ctx); startErr != nil {
		t.Fatal(startErr)
	}
	t.Cleanup(func() {
		if stopErr := svc.Stop(context.WithoutCancel(ctx)); stopErr != nil {
			t.Error(stopErr)
		}
	})

	server := httptest.NewServer(svc.HTTP)
	defer server.Close()

	// 1. Tenant acme creates a note
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/notes", strings.NewReader(`{"body":"quarterly plan"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer acme-token")
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var created struct {
		ID   string `json:"id"`
		Body string `json:"body"`
	}
	if decErr := json.NewDecoder(resp.Body).Decode(&created); decErr != nil || resp.StatusCode != http.StatusCreated || created.ID == "" || created.Body != "quarterly plan" {
		t.Fatalf("POST /notes returned %d %+v, err=%v", resp.StatusCode, created, decErr)
	}

	// 2. Tenant acme reads its own note (200 OK)
	getAcmeReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notes/"+created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	getAcmeReq.Header.Set("Authorization", "Bearer acme-token")
	getAcmeResp, err := server.Client().Do(getAcmeReq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = getAcmeResp.Body.Close() }()
	if getAcmeResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /notes/{id} as acme returned %d, want 200", getAcmeResp.StatusCode)
	}

	// 3. Tenant globex attempts to read acme's note -> 404 enforced by PostgreSQL 17 FORCE RLS
	getGlobexReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notes/"+created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	getGlobexReq.Header.Set("Authorization", "Bearer globex-token")
	getGlobexResp, err := server.Client().Do(getGlobexReq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = getGlobexResp.Body.Close() }()
	if getGlobexResp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant GET /notes/{id} as globex returned %d, want 404", getGlobexResp.StatusCode)
	}

	// 4. Tenant globex lists notes -> empty list (0 leakage)
	listGlobexReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	listGlobexReq.Header.Set("Authorization", "Bearer globex-token")
	listGlobexResp, err := server.Client().Do(listGlobexReq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listGlobexResp.Body.Close() }()
	var listOut struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if decErr := json.NewDecoder(listGlobexResp.Body).Decode(&listOut); decErr != nil || listGlobexResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /notes as globex returned %d, err=%v", listGlobexResp.StatusCode, decErr)
	}
	if len(listOut.Items) != 0 {
		t.Fatalf("expected 0 notes for globex, got %d", len(listOut.Items))
	}

	// 5. Tenant acme lists notes -> sees its 1 note
	listAcmeReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	listAcmeReq.Header.Set("Authorization", "Bearer acme-token")
	listAcmeResp, err := server.Client().Do(listAcmeReq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listAcmeResp.Body.Close() }()
	var acmeList struct {
		Items []struct {
			ID   string `json:"id"`
			Body string `json:"body"`
		} `json:"items"`
	}
	if decErr := json.NewDecoder(listAcmeResp.Body).Decode(&acmeList); decErr != nil || listAcmeResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /notes as acme returned %d, err=%v", listAcmeResp.StatusCode, decErr)
	}
	if len(acmeList.Items) != 1 || acmeList.Items[0].ID != created.ID {
		t.Fatalf("expected 1 note (%s) for acme, got %+v", created.ID, acmeList.Items)
	}
}
