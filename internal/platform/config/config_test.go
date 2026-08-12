package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadUsesDefaultsForOptionalSettings(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	setValidMySQL(t)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got.HTTPAddress != ":8080" {
		t.Errorf("HTTPAddress = %q, want %q", got.HTTPAddress, ":8080")
	}
	if got.ReadTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %s, want 10s", got.ReadTimeout)
	}
	if got.WriteTimeout != 10*time.Second {
		t.Errorf("WriteTimeout = %s, want 10s", got.WriteTimeout)
	}
	if got.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %s, want 60s", got.IdleTimeout)
	}
	if got.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 10s", got.ShutdownTimeout)
	}
	if got.TransactionTimeout != 5*time.Second {
		t.Errorf("TransactionTimeout = %s, want 5s", got.TransactionTimeout)
	}
	if got.DatabaseMaxOpen != 25 {
		t.Errorf("DatabaseMaxOpen = %d, want 25", got.DatabaseMaxOpen)
	}
	if got.DatabaseMaxIdle != 10 {
		t.Errorf("DatabaseMaxIdle = %d, want 10", got.DatabaseMaxIdle)
	}
}

func TestLoadReadsCompleteValidConfiguration(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDRESS", "127.0.0.1:9090")
	t.Setenv("HTTP_READ_TIMEOUT", "3s")
	t.Setenv("HTTP_WRITE_TIMEOUT", "4s")
	t.Setenv("HTTP_IDLE_TIMEOUT", "5s")
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "6s")
	t.Setenv("MYSQL_DATABASE", "ledger")
	t.Setenv("MYSQL_USER", "api")
	t.Setenv("MYSQL_PASSWORD", "s/ecret@value")
	t.Setenv("MYSQL_HOST", "db.internal")
	t.Setenv("MYSQL_PORT", "3307")
	t.Setenv("DATABASE_MAX_OPEN", "11")
	t.Setenv("DATABASE_MAX_IDLE", "7")
	t.Setenv("DATABASE_CONN_MAX_LIFETIME", "9m")
	t.Setenv("TRANSACTION_TIMEOUT", "8s")
	t.Setenv("LOG_LEVEL", "warn")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got.Environment != "production" || got.HTTPAddress != "127.0.0.1:9090" ||
		got.ReadTimeout != 3*time.Second || got.WriteTimeout != 4*time.Second ||
		got.IdleTimeout != 5*time.Second || got.ShutdownTimeout != 6*time.Second ||
		got.DatabaseDSN != "api:s/ecret@value@tcp(db.internal:3307)/ledger?charset=utf8mb4&collation=utf8mb4_0900_ai_ci&parseTime=true" ||
		got.DatabaseMaxOpen != 11 || got.DatabaseMaxIdle != 7 ||
		got.DatabaseConnMaxLifetime != 9*time.Minute || got.TransactionTimeout != 8*time.Second ||
		got.LogLevel != "warn" {
		t.Errorf("Load() = %+v, want complete configured values", got)
	}
}

func TestLoadRejectsMissingMySQLPassword(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	setValidMySQL(t)
	t.Setenv("MYSQL_PASSWORD", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "MYSQL_PASSWORD") {
		t.Fatalf("Load() error = %v, want MYSQL_PASSWORD validation error", err)
	}
}

func TestLoadRejectsInvalidMySQLPort(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	setValidMySQL(t)
	t.Setenv("MYSQL_PORT", "not-a-port")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "MYSQL_PORT") {
		t.Fatalf("Load() error = %v, want MYSQL_PORT validation error", err)
	}
}

func TestLoadRejectsInvalidDuration(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	setValidMySQL(t)
	t.Setenv("HTTP_READ_TIMEOUT", "soon")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "HTTP_READ_TIMEOUT") {
		t.Fatalf("Load() error = %v, want HTTP_READ_TIMEOUT validation error", err)
	}
}

func TestLoadRejectsNonPositivePoolSize(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	setValidMySQL(t)
	t.Setenv("DATABASE_MAX_OPEN", "0")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_MAX_OPEN") {
		t.Fatalf("Load() error = %v, want DATABASE_MAX_OPEN validation error", err)
	}
}

func TestLoadRejectsUnsupportedEnvironment(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	setValidMySQL(t)

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "APP_ENV") {
		t.Fatalf("Load() error = %v, want APP_ENV validation error", err)
	}
}

func setValidMySQL(t *testing.T) {
	t.Helper()
	t.Setenv("MYSQL_DATABASE", "wallet")
	t.Setenv("MYSQL_USER", "wallet")
	t.Setenv("MYSQL_PASSWORD", "secret")
	t.Setenv("MYSQL_HOST", "localhost")
	t.Setenv("MYSQL_PORT", "3306")
}
