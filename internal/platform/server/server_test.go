package server

import (
	"testing"
	"time"

	"github.com/drdofx/voca-ewallet/internal/platform/config"
)

func TestFiberConfigUsesConfiguredTimeouts(t *testing.T) {
	cfg := config.Config{ReadTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 4 * time.Second}
	got := FiberConfig(cfg)
	if got.ReadTimeout != cfg.ReadTimeout || got.WriteTimeout != cfg.WriteTimeout || got.IdleTimeout != cfg.IdleTimeout {
		t.Fatalf("FiberConfig=%+v", got)
	}
}
