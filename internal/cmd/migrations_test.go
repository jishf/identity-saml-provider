// Copyright 2026 Canonical Ltd
// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"strings"
	"testing"
)

func TestMigrationsSubcommands(t *testing.T) {
	// Verify all expected subcommands are registered on migrationsCmd
	expected := map[string]bool{
		"apply":    false,
		"rollback": false,
		"show":     false,
		"check":    false,
	}

	for _, sub := range migrationsCmd.Commands() {
		if _, ok := expected[sub.Name()]; ok {
			expected[sub.Name()] = true
		}
	}

	for name, found := range expected {
		if !found {
			t.Errorf("expected subcommand %q not found on migrations command", name)
		}
	}
}

func TestMigrationsRequiresDSNOrDatabaseEnvironment(t *testing.T) {
	for _, name := range []string{
		"SAML_PROVIDER_DB_HOST",
		"SAML_PROVIDER_DB_NAME",
		"SAML_PROVIDER_DB_USER",
		"SAML_PROVIDER_DB_PASSWORD",
	} {
		t.Setenv(name, "")
	}
	previousDSN := dsn
	dsn = ""
	defer func() { dsn = previousDSN }()

	rootCmd.SetArgs([]string{"migrations", "apply"})

	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "--dsn is required") {
		t.Errorf("expected an error requiring --dsn or database environment settings, got %v", err)
	}
}

func TestMigrationDSNFromEnvironment(t *testing.T) {
	for name, value := range map[string]string{
		"SAML_PROVIDER_DB_HOST":     "postgres",
		"SAML_PROVIDER_DB_NAME":     "saml_provider",
		"SAML_PROVIDER_DB_USER":     "saml_user",
		"SAML_PROVIDER_DB_PASSWORD": "p@ss:word/123",
		"SAML_PROVIDER_DB_PORT":     "5432",
		"SAML_PROVIDER_DB_SSLMODE":  "verify-full",
	} {
		t.Setenv(name, value)
	}
	previousDSN := dsn
	dsn = ""
	defer func() { dsn = previousDSN }()

	got, err := migrationDSN()
	if err != nil {
		t.Fatalf("migrationDSN() error: %v", err)
	}

	const want = "postgres://saml_user:p%40ss%3Aword%2F123@postgres:5432/saml_provider?sslmode=verify-full"
	if got != want {
		t.Errorf("migrationDSN() = %q, want %q", got, want)
	}
}

func TestMigrationsRollbackVersionFlag(t *testing.T) {
	// Verify rollback command has --version flag
	flag := migrationsRollbackCmd.Flags().Lookup("version")
	if flag == nil {
		t.Error("expected --version flag on migrations rollback command")
	}
}

func TestMigrationsShowNoHeadersFlag(t *testing.T) {
	// Verify show command has --no-headers flag
	flag := migrationsShowCmd.Flags().Lookup("no-headers")
	if flag == nil {
		t.Error("expected --no-headers flag on migrations show command")
	}
}
