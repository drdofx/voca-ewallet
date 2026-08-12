package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRequestIDAcceptsValidOrGeneratesUUID(t *testing.T) {
	app := fiber.New()
	app.Use(RequestID())
	app.Get("/", func(c fiber.Ctx) error { return c.SendStatus(204) })
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-ID", "upstream-123")
	resp, _ := app.Test(req)
	if got := resp.Header.Get("X-Request-ID"); got != "upstream-123" {
		t.Fatalf("request ID=%q", got)
	}
	req = httptest.NewRequest("GET", "/", nil)
	resp, _ = app.Test(req)
	if got := resp.Header.Get("X-Request-ID"); len(got) != 36 {
		t.Fatalf("generated request ID=%q", got)
	}
}

func TestRecoveryConvertsPanicAndAccessLogUsesRouteTemplate(t *testing.T) {
	core, observed := observer.New(zap.DebugLevel)
	logger := zap.New(core)
	app := fiber.New()
	app.Use(RequestID(), AccessLog(logger), Recovery(logger))
	app.Get("/wallets/:id", func(fiber.Ctx) error { panic("boom") })
	resp, err := app.Test(httptest.NewRequest("GET", "/wallets/sensitive-value", nil))
	if err != nil || resp.StatusCode != 500 {
		t.Fatalf("status=%d err=%v", resp.StatusCode, err)
	}
	entries := observed.All()
	if len(entries) < 2 {
		t.Fatalf("logs=%d, want recovery and completion", len(entries))
	}
	var completion map[string]any
	for _, entry := range entries {
		if entry.Message == "request completed" {
			completion = entry.ContextMap()
		}
	}
	if completion == nil {
		t.Fatal("completion log missing")
	}
	if completion["route"] != "/wallets/:id" {
		t.Fatalf("completion fields=%v", completion)
	}
	if completion["status"] != int64(500) {
		t.Fatalf("completion status=%v, want 500", completion["status"])
	}
	if completion["path"] != nil || completion["idempotency_key"] != nil {
		t.Fatalf("sensitive field logged: %v", completion)
	}
}

func TestHealthEndpointsSeparateLivenessAndReadiness(t *testing.T) {
	pinger := &fakePinger{}
	app := fiber.New()
	RegisterHealth(app, pinger, 20*time.Millisecond)
	resp, _ := app.Test(httptest.NewRequest("GET", "/health/live", nil))
	if resp.StatusCode != 200 || pinger.calls != 0 {
		t.Fatalf("live status=%d calls=%d", resp.StatusCode, pinger.calls)
	}
	resp, _ = app.Test(httptest.NewRequest("GET", "/health/ready", nil))
	if resp.StatusCode != 200 || pinger.calls != 1 {
		t.Fatalf("ready status=%d calls=%d", resp.StatusCode, pinger.calls)
	}
	pinger.err = errors.New("down")
	resp, _ = app.Test(httptest.NewRequest("GET", "/health/ready", nil))
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("failed readiness status=%d", resp.StatusCode)
	}
}

type fakePinger struct {
	calls int
	err   error
}

func (f *fakePinger) PingContext(context.Context) error { f.calls++; return f.err }
