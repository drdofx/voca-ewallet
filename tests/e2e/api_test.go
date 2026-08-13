//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type apiClient struct {
	baseURL string
	http    *http.Client
}

type apiResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

func TestWalletLifecycleThroughHTTP(t *testing.T) {
	client := newAPIClient()
	waitUntilReady(t, client)

	ownerOne := "e2e-owner-" + randomID(t)
	ownerTwo := "e2e-owner-" + randomID(t)
	walletOne := createWallet(t, client, ownerOne, "USD", randomID(t))
	walletTwo := createWallet(t, client, ownerTwo, "USD", randomID(t))

	t.Run("duplicate wallet", func(t *testing.T) {
		response := client.do(t, http.MethodPost, "/api/v1/wallets", randomID(t), map[string]string{"owner_id": ownerOne, "currency": "USD"})
		assertStatus(t, response, http.StatusConflict)
		assertErrorCode(t, response, "WALLET_ALREADY_EXISTS")
	})

	topupKey := randomID(t)
	topUp := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/topup", topupKey, map[string]string{"amount": "1000.505"})
	assertStatus(t, topUp, http.StatusOK)
	assertJSONField(t, topUp, "data.balance", "1000.51")

	t.Run("idempotent replay", func(t *testing.T) {
		replay := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/topup", topupKey, map[string]string{"amount": "1000.505"})
		assertStatus(t, replay, http.StatusOK)
		if replay.Header.Get("Idempotent-Replayed") != "true" {
			t.Fatalf("Idempotent-Replayed=%q", replay.Header.Get("Idempotent-Replayed"))
		}
		assertJSONField(t, replay, "data.balance", "1000.51")
	})

	t.Run("idempotency conflict", func(t *testing.T) {
		conflict := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/topup", topupKey, map[string]string{"amount": "1.00"})
		assertStatus(t, conflict, http.StatusConflict)
		assertErrorCode(t, conflict, "IDEMPOTENCY_KEY_REUSED")
	})

	large := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/topup", randomID(t), map[string]string{"amount": "1000000000.00"})
	assertStatus(t, large, http.StatusOK)
	assertJSONField(t, large, "data.balance", "1000001000.51")

	paid := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/pay", randomID(t), map[string]string{"amount": "200.10"})
	assertStatus(t, paid, http.StatusOK)
	assertJSONField(t, paid, "data.balance", "1000000800.41")

	transfer := client.do(t, http.MethodPost, "/api/v1/wallets/transfer", randomID(t), map[string]string{
		"source_wallet_id": walletOne, "destination_wallet_id": walletTwo, "amount": "300.40",
	})
	assertStatus(t, transfer, http.StatusOK)
	assertJSONField(t, transfer, "data.source_balance", "1000000500.01")
	assertJSONField(t, transfer, "data.destination_balance", "300.40")

	getOne := client.do(t, http.MethodGet, "/api/v1/wallets/"+walletOne, "", nil)
	assertStatus(t, getOne, http.StatusOK)
	assertJSONField(t, getOne, "data.balance", "1000000500.01")

	t.Run("insufficient funds", func(t *testing.T) {
		response := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletTwo+"/pay", randomID(t), map[string]string{"amount": "1000.00"})
		assertStatus(t, response, http.StatusUnprocessableEntity)
		assertErrorCode(t, response, "INSUFFICIENT_BALANCE")
	})

	t.Run("request validation", func(t *testing.T) {
		missingKey := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/topup", "", map[string]string{"amount": "1.00"})
		assertStatus(t, missingKey, http.StatusBadRequest)
		assertErrorCode(t, missingKey, "INVALID_IDEMPOTENCY_KEY")

		unknownField := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletOne+"/topup", randomID(t), map[string]string{"amount": "1.00", "unknown": "value"})
		assertStatus(t, unknownField, http.StatusBadRequest)
		assertErrorCode(t, unknownField, "INVALID_REQUEST")
	})

	suspended := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletTwo+"/suspend", randomID(t), map[string]string{})
	assertStatus(t, suspended, http.StatusOK)
	assertJSONField(t, suspended, "data.status", "SUSPENDED")

	rejected := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletTwo+"/topup", randomID(t), map[string]string{"amount": "1.00"})
	assertStatus(t, rejected, http.StatusUnprocessableEntity)
	assertErrorCode(t, rejected, "WALLET_SUSPENDED")

	unsuspended := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletTwo+"/unsuspend", randomID(t), map[string]string{})
	assertStatus(t, unsuspended, http.StatusOK)
	assertJSONField(t, unsuspended, "data.status", "ACTIVE")

	restored := client.do(t, http.MethodPost, "/api/v1/wallets/"+walletTwo+"/topup", randomID(t), map[string]string{"amount": "1.00"})
	assertStatus(t, restored, http.StatusOK)
	assertJSONField(t, restored, "data.balance", "301.40")

	t.Run("ledger pagination", func(t *testing.T) {
		pageOne := client.do(t, http.MethodGet, "/api/v1/wallets/"+walletOne+"/ledger?limit=2", "", nil)
		assertStatus(t, pageOne, http.StatusOK)
		entries := jsonArrayField(t, pageOne, "data.entries")
		if len(entries) != 2 {
			t.Fatalf("first page entries=%d, want 2", len(entries))
		}
		cursor := jsonStringField(t, pageOne, "data.next_cursor")
		if cursor == "" {
			t.Fatal("first page next_cursor is empty")
		}
		pageTwo := client.do(t, http.MethodGet, "/api/v1/wallets/"+walletOne+"/ledger?limit=2&cursor="+cursor, "", nil)
		assertStatus(t, pageTwo, http.StatusOK)
		secondEntries := jsonArrayField(t, pageTwo, "data.entries")
		if got := len(secondEntries); got != 2 {
			t.Fatalf("second page entries=%d, want 2", got)
		}
		assertLedgerEntries(t, append(entries, secondEntries...), map[string]string{
			"TOPUP:1000.51":        "1000.51",
			"TOPUP:1000000000.00":  "1000001000.51",
			"PAYMENT:-200.10":      "1000000800.41",
			"TRANSFER_OUT:-300.40": "1000000500.01",
		})
	})
}

func newAPIClient() *apiClient {
	baseURL := os.Getenv("E2E_BASE_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8081"
	}
	return &apiClient{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 3 * time.Second}}
}

func waitUntilReady(t *testing.T, client *apiClient) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		response, err := client.request(http.MethodGet, "/health/ready", "", nil)
		if err == nil && response.Status == http.StatusOK {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("API did not become ready at %s: %v", client.baseURL, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func createWallet(t *testing.T, client *apiClient, owner, currency, key string) string {
	t.Helper()
	response := client.do(t, http.MethodPost, "/api/v1/wallets", key, map[string]string{"owner_id": owner, "currency": currency})
	assertStatus(t, response, http.StatusCreated)
	assertJSONField(t, response, "data.balance", "0.00")
	return jsonStringField(t, response, "data.wallet_id")
}

func (c *apiClient) do(t *testing.T, method, path, key string, payload any) apiResponse {
	t.Helper()
	response, err := c.request(method, path, key, payload)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return response
}

func (c *apiClient) request(method, path, key string, payload any) (apiResponse, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return apiResponse{}, err
		}
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, c.baseURL+path, body)
	if err != nil {
		return apiResponse{}, err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return apiResponse{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return apiResponse{}, err
	}
	return apiResponse{Status: response.StatusCode, Header: response.Header.Clone(), Body: raw}, nil
}

func assertStatus(t *testing.T, response apiResponse, want int) {
	t.Helper()
	if response.Status != want {
		t.Fatalf("status=%d want=%d body=%s", response.Status, want, response.Body)
	}
}

func assertErrorCode(t *testing.T, response apiResponse, want string) {
	t.Helper()
	assertJSONField(t, response, "error.code", want)
}

func assertJSONField(t *testing.T, response apiResponse, path, want string) {
	t.Helper()
	if got := jsonStringField(t, response, path); got != want {
		t.Fatalf("%s=%q want=%q body=%s", path, got, want, response.Body)
	}
}

func jsonStringField(t *testing.T, response apiResponse, path string) string {
	t.Helper()
	value := jsonField(t, response, path)
	stringValue, ok := value.(string)
	if !ok {
		t.Fatalf("%s is %T, want string; body=%s", path, value, response.Body)
	}
	return stringValue
}

func jsonArrayField(t *testing.T, response apiResponse, path string) []any {
	t.Helper()
	value := jsonField(t, response, path)
	array, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is %T, want array; body=%s", path, value, response.Body)
	}
	return array
}

func jsonField(t *testing.T, response apiResponse, path string) any {
	t.Helper()
	var current any
	if err := json.Unmarshal(response.Body, &current); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, response.Body)
	}
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("%s does not traverse an object; body=%s", path, response.Body)
		}
		current, ok = object[segment]
		if !ok {
			t.Fatalf("missing %s; body=%s", path, response.Body)
		}
	}
	return current
}

func assertLedgerEntries(t *testing.T, entries []any, want map[string]string) {
	t.Helper()
	got := make(map[string]string, len(entries))
	for _, raw := range entries {
		entry, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("ledger entry is %T, want object", raw)
		}
		entryType, typeOK := entry["type"].(string)
		amount, amountOK := entry["amount"].(string)
		balanceAfter, balanceOK := entry["balance_after"].(string)
		if !typeOK || !amountOK || !balanceOK {
			t.Fatalf("invalid ledger entry=%v", entry)
		}
		got[entryType+":"+amount] = balanceAfter
	}
	if len(got) != len(want) {
		t.Fatalf("ledger entries=%v want=%v", got, want)
	}
	for key, balance := range want {
		if got[key] != balance {
			t.Fatalf("ledger %s balance_after=%q want=%q; all=%v", key, got[key], balance, got)
		}
	}
}

func randomID(t *testing.T) string {
	t.Helper()
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(raw[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", encoded[:8], encoded[8:12], encoded[12:16], encoded[16:20], encoded[20:])
}
