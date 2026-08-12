package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	"github.com/gofiber/fiber/v3"
)

func TestMutationRoutesRequireIdempotencyKey(t *testing.T) {
	app := testApp(&fakeServices{})
	for _, tc := range []struct{ method, path, body string }{
		{"POST", "/api/v1/wallets", `{"owner_id":"owner","currency":"USD"}`},
		{"POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/topup", `{"amount":"1.00"}`},
		{"POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/pay", `{"amount":"1.00"}`},
		{"POST", "/api/v1/wallets/transfer", `{"source_wallet_id":"00000000-0000-0000-0000-000000000001","destination_wallet_id":"00000000-0000-0000-0000-000000000002","amount":"1.00"}`},
		{"POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/suspend", `{}`},
		{"POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/unsuspend", `{}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil || resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s %s status=%v err=%v", tc.method, tc.path, resp.StatusCode, err)
		}
	}
}

func TestUnsuspendRouteDispatchesUnsuspendOperation(t *testing.T) {
	services := &fakeServices{response: application.StoredResponse{Status: http.StatusOK, Body: json.RawMessage(`{"data":{"status":"ACTIVE"}}`)}}
	app := testApp(services)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallets/00000000-0000-0000-0000-000000000001/unsuspend", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "unsuspend-key")
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK || services.lastOperationType != application.OperationUnsuspend {
		t.Fatalf("status=%d err=%v operation=%s", resp.StatusCode, err, services.lastOperationType)
	}
}

func TestTopUpRejectsNumericAmountAndUnknownField(t *testing.T) {
	app := testApp(&fakeServices{})
	for _, body := range []string{`{"amount":12.34}`, `{"amount":"12.34","extra":true}`} {
		req := httptest.NewRequest("POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/topup", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "key")
		resp, _ := app.Test(req)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("body=%s status=%d", body, resp.StatusCode)
		}
	}
}

func TestCreateRejectsOversizeOwnerAndFakeJSONContentType(t *testing.T) {
	app := testApp(&fakeServices{})
	oversize := bytes.Repeat([]byte{'a'}, 129)
	body, _ := json.Marshal(map[string]string{"owner_id": string(oversize), "currency": "USD"})
	for _, contentType := range []string{"application/json", "application/json-malicious"} {
		req := httptest.NewRequest("POST", "/api/v1/wallets", bytes.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Idempotency-Key", "key")
		resp, _ := app.Test(req)
		if resp.StatusCode != 400 {
			t.Fatalf("content-type=%s status=%d", contentType, resp.StatusCode)
		}
	}
}

func TestTopUpNormalizesAmountAndReturnsStringMoney(t *testing.T) {
	services := &fakeServices{response: application.StoredResponse{Status: 200, Body: json.RawMessage(`{"data":{"balance":"12.35"}}`)}}
	app := testApp(services)
	req := httptest.NewRequest("POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/topup", bytes.NewBufferString(`{"amount":"12.345"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "key")
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != 200 || services.lastAmount != "12.35" {
		t.Fatalf("status=%d err=%v amount=%s", resp.StatusCode, err, services.lastAmount)
	}
	if got := resp.Header.Get("Idempotent-Replayed"); got != "" {
		t.Fatalf("Idempotent-Replayed = %q for a new response", got)
	}
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body["data"].(map[string]any)["balance"] != "12.35" {
		t.Fatalf("body=%v", body)
	}
}

func TestStoredReplaySetsIdempotentReplayedHeader(t *testing.T) {
	services := &fakeServices{response: application.StoredResponse{
		Status:   http.StatusOK,
		Body:     json.RawMessage(`{"data":{"balance":"12.35"}}`),
		Replayed: true,
	}}
	app := testApp(services)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallets/00000000-0000-0000-0000-000000000001/topup", bytes.NewBufferString(`{"amount":"12.35"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "key")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Header.Get("Idempotent-Replayed"); got != "true" {
		t.Fatalf("Idempotent-Replayed = %q, want true", got)
	}
}

func TestRoutesRejectInvalidUUIDAndMapApplicationErrors(t *testing.T) {
	services := &fakeServices{err: application.ErrWalletNotFound}
	app := testApp(services)
	req := httptest.NewRequest("GET", "/api/v1/wallets/not-a-uuid", nil)
	resp, _ := app.Test(req)
	if resp.StatusCode != 400 {
		t.Fatalf("invalid UUID status=%d", resp.StatusCode)
	}
	req = httptest.NewRequest("GET", "/api/v1/wallets/00000000-0000-0000-0000-000000000001", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != 404 {
		t.Fatalf("not found status=%d", resp.StatusCode)
	}
}

func TestStoredBusinessErrorGetsCurrentRequestID(t *testing.T) {
	services := &fakeServices{response: application.StoredResponse{Status: 422, Body: json.RawMessage(`{"error":{"code":"INSUFFICIENT_BALANCE","message":"insufficient"}}`)}}
	app := fiber.New()
	app.Use(RequestID())
	RegisterRoutes(app, NewHandlers(services))
	req := httptest.NewRequest("POST", "/api/v1/wallets/00000000-0000-0000-0000-000000000001/pay", bytes.NewBufferString(`{"amount":"1.00"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "pay-key")
	resp, _ := app.Test(req)
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body["request_id"] != resp.Header.Get("X-Request-ID") {
		t.Fatalf("body=%v header=%s", body, resp.Header.Get("X-Request-ID"))
	}
}

func testApp(services Services) *fiber.App {
	app := fiber.New()
	RegisterRoutes(app, NewHandlers(services))
	return app
}

type fakeServices struct {
	response          application.StoredResponse
	err               error
	lastAmount        string
	lastOperationType application.OperationType
}

func (f *fakeServices) CreateWallet(context.Context, application.CreateWalletCommand) (application.StoredResponse, error) {
	return f.response, f.err
}
func (f *fakeServices) TopUp(_ context.Context, command application.AmountCommand) (application.StoredResponse, error) {
	f.lastAmount = command.Amount.String()
	return f.response, f.err
}
func (f *fakeServices) Pay(context.Context, application.AmountCommand) (application.StoredResponse, error) {
	return f.response, f.err
}
func (f *fakeServices) Transfer(context.Context, application.TransferCommand) (application.StoredResponse, error) {
	return f.response, f.err
}
func (f *fakeServices) Suspend(context.Context, application.WalletCommand) (application.StoredResponse, error) {
	return f.response, f.err
}
func (f *fakeServices) Unsuspend(_ context.Context, command application.WalletCommand) (application.StoredResponse, error) {
	f.lastOperationType = command.Meta.OperationType
	return f.response, f.err
}
func (f *fakeServices) GetWallet(context.Context, string) (application.WalletView, error) {
	return application.WalletView{}, f.err
}
func (f *fakeServices) ListLedger(context.Context, string, string, int) (application.LedgerPage, error) {
	return application.LedgerPage{}, f.err
}
