//go:build integration

package integration_test

import (
	"strings"
	"testing"
)

func TestTestDatabaseDSNUsesDedicatedTestCredentialsAndAddress(t *testing.T) {
	t.Setenv("MYSQL_TEST_DATABASE", "wallet_test")
	t.Setenv("MYSQL_TEST_USER", "test_api")
	t.Setenv("MYSQL_TEST_PASSWORD", "test_secret")
	t.Setenv("MYSQL_TEST_HOST", "127.0.0.2")
	t.Setenv("MYSQL_TEST_PORT", "3307")

	dsn, enabled, err := testDatabaseDSNFromEnv()
	if err != nil {
		t.Fatalf("testDatabaseDSNFromEnv() error = %v", err)
	}
	if !enabled {
		t.Fatal("testDatabaseDSNFromEnv() enabled = false, want true")
	}
	want := "test_api:test_secret@tcp(127.0.0.2:3307)/wallet_test?charset=utf8mb4&collation=utf8mb4_0900_ai_ci&parseTime=true"
	if dsn != want {
		t.Fatalf("testDatabaseDSNFromEnv() DSN = %q, want %q", dsn, want)
	}
}

func TestTestDatabaseDSNRequiresExplicitTestDatabase(t *testing.T) {
	t.Setenv("MYSQL_TEST_DATABASE", "")

	_, enabled, err := testDatabaseDSNFromEnv()
	if err != nil {
		t.Fatalf("testDatabaseDSNFromEnv() error = %v", err)
	}
	if enabled {
		t.Fatal("testDatabaseDSNFromEnv() enabled = true, want false")
	}
}

func TestTestDatabaseDSNRequiresDedicatedTestPassword(t *testing.T) {
	t.Setenv("MYSQL_TEST_DATABASE", "wallet_test")
	t.Setenv("MYSQL_TEST_USER", "test_api")
	t.Setenv("MYSQL_TEST_PASSWORD", "")

	_, _, err := testDatabaseDSNFromEnv()
	if err == nil || !strings.Contains(err.Error(), "MYSQL_TEST_PASSWORD") {
		t.Fatalf("testDatabaseDSNFromEnv() error = %v, want MYSQL_TEST_PASSWORD error", err)
	}
}
