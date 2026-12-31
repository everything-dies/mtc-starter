package main

import "testing"

func TestResolveMigrateURL(t *testing.T) {
	t.Setenv("SC_MIGRATE_DATABASE_URL", "")
	t.Setenv("SC_DATABASE_URL", "")
	if got := resolveMigrateURL(); got != "" {
		t.Fatalf("got %q, want empty", got)
	}

	t.Setenv("SC_DATABASE_URL", "postgres://app@localhost/db")
	if got := resolveMigrateURL(); got != "postgres://app@localhost/db" {
		t.Fatalf("got %q, want fallback SC_DATABASE_URL", got)
	}

	t.Setenv("SC_MIGRATE_DATABASE_URL", "postgres://owner@localhost/db")
	if got := resolveMigrateURL(); got != "postgres://owner@localhost/db" {
		t.Fatalf("got %q, want SC_MIGRATE_DATABASE_URL", got)
	}
}

func TestShouldSeedTenants(t *testing.T) {
	t.Setenv("MTC_STARTER_SEED_TENANTS", "")
	t.Setenv("MTC_STARTER_STANDALONE", "")
	if shouldSeedTenants() {
		t.Fatal("expected false when unset")
	}

	t.Setenv("MTC_STARTER_STANDALONE", "true")
	if !shouldSeedTenants() {
		t.Fatal("expected true when MTC_STARTER_STANDALONE=true")
	}

	t.Setenv("MTC_STARTER_STANDALONE", "")
	t.Setenv("MTC_STARTER_SEED_TENANTS", "1")
	if !shouldSeedTenants() {
		t.Fatal("expected true when MTC_STARTER_SEED_TENANTS=1")
	}
}

func TestBootstrapRolesNoPasswordIsNoOp(t *testing.T) {
	if err := bootstrapRoles(t.Context(), "postgres://unused", ""); err != nil {
		t.Fatalf("expected nil when appPassword is empty, got %v", err)
	}
}
