-- +goose Up
SET LOCAL ROLE service_contracts_owner;
CREATE TABLE public.notes (
    tenant text NOT NULL DEFAULT current_setting('app.tenant', true) REFERENCES public.tenants(id),
    id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    body text NOT NULL,
    PRIMARY KEY (tenant, id)
);
SELECT public.tenant_table('public.notes');
ALTER TABLE public.notes FORCE ROW LEVEL SECURITY;
RESET ROLE;

-- +goose Down
DROP TABLE public.notes;
