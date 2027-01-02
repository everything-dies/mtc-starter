# mtc-starter

[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/mtc-starter)

**[Live Interactive Anatomy X-Ray](https://everything-dies.github.io/mtc-starter/) · [OpenAPI 3.1](https://everything-dies.github.io/mtc-starter/openapi.json) · [TypeScript Client](https://everything-dies.github.io/mtc-starter/client.ts) · [mtc Architecture Guide](https://mtc.everything-dies.org/)**

A minimal, production-ready Go + PostgreSQL 17 starter service built on **[Mechanization Takes Command (`mtc`)](https://mtc.everything-dies.org/)** (`v0.19.4`) with zero `replace` directives.

Click **Deploy on Railway** (provisions PostgreSQL 17 + PostGIS 3.5 + `mtc-starter` in one click with zero manual SQL) or **Use this template** on GitHub to get a working multi-tenant API with forced Row-Level Security (`FORCE ROW LEVEL SECURITY`), adaptive load shedding (`mtc-guard`), OpenTelemetry metrics/traces, generated OpenAPI 3.1 / TypeScript SDK / interactive System Anatomy X-Ray, and CI architecture gates wired from day one.

## What Is Wired Out of the Box

- **3 multi-tenant HTTP endpoints** (`POST /notes`, `GET /notes/{id}`, `GET /notes`) backed by `sqlc`, typed table handles, and PostgreSQL 17 `FORCE ROW LEVEL SECURITY` (`store/migrations/00001_notes.sql`).
- **Compile-time AST boundaries:** transactional handlers receive a service-free `factory.Env`; calling network clients inside a transaction fails at compile time.
- **Adaptive AIMD load shedding (`mtc-guard@v0.1.1`):** wired via `host.Settings.OnPool` (live `pgxpool.Stat()` saturation), `host.Settings.RegisterMetrics` (`mtc_guard_*` on `:9090/metrics`), and `host.Settings.WrapHandler`.
- **Standard OTLP/HTTP trace export (`cmd/host/tracing.go`):** zero overhead when unset; activates automatically when `OTEL_EXPORTER_OTLP_ENDPOINT` or `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` is configured.
- **Zero-manual-SQL PaaS bootstrap (`cmd/migrate/main.go`):** when `SC_APP_PASSWORD` is provided alongside `SC_MIGRATE_DATABASE_URL`, `/app/migrate` enables PostGIS, creates/updates the restricted `service_contracts_app` role (`NOSUPERUSER NOBYPASSRLS`), and applies all core and application migrations under one advisory lock.
- **Zero-drift generated specs & CI gates (including Gate 5 `mtc check` with AST `time.Sleep` hygiene + quantified receipt):** [`openapi.json`](openapi.json), [`client.ts`](client.ts), [`topology.mmd`](topology.mmd), [`anatomy.html`](anatomy.html), [`.github/workflows/ci.yml`](.github/workflows/ci.yml), and [`.github/workflows/mtc-pr-gate.yml`](.github/workflows/mtc-pr-gate.yml).
- **Coding-agent oracle ready:** [`AGENTS.md`](AGENTS.md) and [`.mcp.json`](.mcp.json) wired to `go tool mtc mcp` (featuring the `mtc_workspace_snapshot` MCP blackboard) alongside `mtc init agent --detect`.
- **12 official Circle 2 satellites** available via `go tool mtc add`.

## Try Multi-Tenant `FORCE ROW LEVEL SECURITY` in 30 Seconds

With standalone demo mode enabled (`MTC_STARTER_STANDALONE=true`, active by default in `docker-compose.yml` and the Railway starter template; disabled automatically if `SC_ENVIRONMENT=prod`):

```sh
BASE_URL=http://127.0.0.1:8080 # or your Railway URL

# 1. Mint a demo JWT for tenant "acme" and create a note
ACME_TOKEN=$(curl -sS -X POST "$BASE_URL/dev/token" -d '{"tenant":"acme"}' | jq -r .access_token)
NOTE_ID=$(curl -sS -X POST "$BASE_URL/notes" \
  -H "Authorization: Bearer $ACME_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"body":"hello from acme"}' | jq -r .id)

# 2. Tenant "acme" reads its own note -> 200 OK
curl -sS "$BASE_URL/notes/$NOTE_ID" -H "Authorization: Bearer $ACME_TOKEN"

# 3. Mint a demo JWT for tenant "globex" and attempt to read acme's note -> 404 Not Found
#    (enforced by PostgreSQL 17 FORCE ROW LEVEL SECURITY, not application WHERE clauses)
GLOBEX_TOKEN=$(curl -sS -X POST "$BASE_URL/dev/token" -d '{"tenant":"globex"}' | jq -r .access_token)
curl -i -sS "$BASE_URL/notes/$NOTE_ID" -H "Authorization: Bearer $GLOBEX_TOKEN"
```

When moving to production, set `MTC_STARTER_STANDALONE=false`, `SC_ENVIRONMENT=prod`, and configure your real identity provider via `SC_JWKS_URL`, `SC_JWT_ISSUER`, and `SC_JWT_AUDIENCE` (or attach [`mtc-auth`](https://github.com/everything-dies/mtc-auth)).

## Run Locally

```sh
docker compose up --build
```

The API serves on `http://127.0.0.1:8080` (`/`, `/readyz`, `/openapi.json`, `/notes`); operational Prometheus metrics serve on `http://127.0.0.1:9090/metrics`. To include local Prometheus (`:9091`) and Grafana OSS (`:3000`):

```sh
docker compose --profile obs up --build
```

## Verify & Develop

Requires Go 1.27.5, a C compiler, and PostgreSQL 17 + PostGIS 3.5 (either via Docker or `STORETEST_DATABASE_URL`):

```sh
./verify.sh
./lint.sh
```

To add a new endpoint, create `features/<name>/feature.json` and run `go generate ./...` — `mtc` writes a typed `contracts.go` stub with exact signatures, checks AST invariants, and regenerates `zz_generated.go`.

## Ecosystem

- Framework core & docs: [mtc.everything-dies.org](https://mtc.everything-dies.org/) · [`everything-dies/mechanization-takes-command`](https://github.com/everything-dies/mechanization-takes-command)
- Full 229-endpoint reference showcase: [`fernandocamargo/hotel-twin`](https://github.com/fernandocamargo/hotel-twin) · [Live WebGL2 X-Ray](https://hotel-twin.everything-dies.org/) · [Live Grafana Ops Dashboard](https://gigantickiwi470.grafana.net/public-dashboards/8a53cc365f2f4bb59703e37ed8bcdeb9)

## License

Licensed under [Apache-2.0](LICENSE).
