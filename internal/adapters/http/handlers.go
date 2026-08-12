package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type Services interface {
	CreateWallet(context.Context, application.CreateWalletCommand) (application.StoredResponse, error)
	TopUp(context.Context, application.AmountCommand) (application.StoredResponse, error)
	Pay(context.Context, application.AmountCommand) (application.StoredResponse, error)
	Transfer(context.Context, application.TransferCommand) (application.StoredResponse, error)
	Suspend(context.Context, application.WalletCommand) (application.StoredResponse, error)
	Unsuspend(context.Context, application.WalletCommand) (application.StoredResponse, error)
	GetWallet(context.Context, string) (application.WalletView, error)
	ListLedger(context.Context, string, string, int) (application.LedgerPage, error)
}

type Handlers struct{ services Services }

func NewHandlers(services Services) *Handlers { return &Handlers{services: services} }

func (h *Handlers) CreateWallet(c fiber.Ctx) error {
	key, ok := idempotencyKey(c)
	if !ok {
		return writeError(c, 400, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is required and must contain visible ASCII")
	}
	var request createWalletRequest
	if err := decodeStrict(c, &request); err != nil {
		return badRequest(c, err)
	}
	if strings.TrimSpace(request.OwnerID) == "" || len(request.OwnerID) > 128 {
		return writeError(c, 400, "INVALID_OWNER_ID", "owner_id must contain 1 to 128 characters")
	}
	currency, err := domain.ParseCurrency(request.Currency)
	if err != nil {
		return writeError(c, 400, domainErrorCode(err, domain.CodeInvalidCurrency), err.Error())
	}
	meta := mutationMeta(key, application.OperationCreateWallet, "POST", "/api/v1/wallets", struct{ OwnerID, Currency string }{request.OwnerID, currency.String()})
	response, err := h.services.CreateWallet(c.Context(), application.CreateWalletCommand{Meta: meta, OwnerID: request.OwnerID, Currency: currency})
	if err != nil {
		return writeApplicationError(c, err)
	}
	return writeStored(c, response)
}

func (h *Handlers) TopUp(c fiber.Ctx) error {
	return h.amountMutation(c, application.OperationTopUp, h.services.TopUp)
}
func (h *Handlers) Pay(c fiber.Ctx) error {
	return h.amountMutation(c, application.OperationPayment, h.services.Pay)
}

func (h *Handlers) amountMutation(c fiber.Ctx, operationType application.OperationType, execute func(context.Context, application.AmountCommand) (application.StoredResponse, error)) error {
	key, ok := idempotencyKey(c)
	if !ok {
		return writeError(c, 400, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is required and must contain visible ASCII")
	}
	id, err := walletID(c.Params("id"))
	if err != nil {
		return writeError(c, 400, "INVALID_WALLET_ID", err.Error())
	}
	var request amountRequest
	if err := decodeStrict(c, &request); err != nil {
		return badRequest(c, err)
	}
	amount, err := domain.ParseMoney(request.Amount)
	if err != nil {
		return writeError(c, 400, domainErrorCode(err, domain.CodeInvalidAmount), err.Error())
	}
	route := "/api/v1/wallets/{id}/topup"
	if operationType == application.OperationPayment {
		route = "/api/v1/wallets/{id}/pay"
	}
	meta := mutationMeta(key, operationType, "POST", route, struct{ WalletID, Amount string }{id, amount.String()})
	response, err := execute(c.Context(), application.AmountCommand{Meta: meta, WalletID: id, Amount: amount})
	if err != nil {
		return writeApplicationError(c, err)
	}
	return writeStored(c, response)
}

func (h *Handlers) Transfer(c fiber.Ctx) error {
	key, ok := idempotencyKey(c)
	if !ok {
		return writeError(c, 400, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is required and must contain visible ASCII")
	}
	var request transferRequest
	if err := decodeStrict(c, &request); err != nil {
		return badRequest(c, err)
	}
	source, err := walletID(request.SourceWalletID)
	if err != nil {
		return writeError(c, 400, "INVALID_SOURCE_WALLET_ID", err.Error())
	}
	destination, err := walletID(request.DestinationWalletID)
	if err != nil {
		return writeError(c, 400, "INVALID_DESTINATION_WALLET_ID", err.Error())
	}
	amount, err := domain.ParseMoney(request.Amount)
	if err != nil {
		return writeError(c, 400, domainErrorCode(err, domain.CodeInvalidAmount), err.Error())
	}
	canonical := struct{ Source, Destination, Amount string }{source, destination, amount.String()}
	meta := mutationMeta(key, application.OperationTransfer, "POST", "/api/v1/wallets/transfer", canonical)
	response, err := h.services.Transfer(c.Context(), application.TransferCommand{Meta: meta, SourceWalletID: source, DestinationWalletID: destination, Amount: amount})
	if err != nil {
		return writeApplicationError(c, err)
	}
	return writeStored(c, response)
}

func (h *Handlers) Suspend(c fiber.Ctx) error {
	key, ok := idempotencyKey(c)
	if !ok {
		return writeError(c, 400, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is required and must contain visible ASCII")
	}
	id, err := walletID(c.Params("id"))
	if err != nil {
		return writeError(c, 400, "INVALID_WALLET_ID", err.Error())
	}
	if len(c.Body()) > 0 {
		var empty struct{}
		if err := decodeStrict(c, &empty); err != nil {
			return badRequest(c, err)
		}
	}
	meta := mutationMeta(key, application.OperationSuspend, "POST", "/api/v1/wallets/{id}/suspend", struct{ WalletID string }{id})
	response, err := h.services.Suspend(c.Context(), application.WalletCommand{Meta: meta, WalletID: id})
	if err != nil {
		return writeApplicationError(c, err)
	}
	return writeStored(c, response)
}

func (h *Handlers) Unsuspend(c fiber.Ctx) error {
	key, ok := idempotencyKey(c)
	if !ok {
		return writeError(c, 400, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is required and must contain visible ASCII")
	}
	id, err := walletID(c.Params("id"))
	if err != nil {
		return writeError(c, 400, "INVALID_WALLET_ID", err.Error())
	}
	if len(c.Body()) > 0 {
		var empty struct{}
		if err := decodeStrict(c, &empty); err != nil {
			return badRequest(c, err)
		}
	}
	meta := mutationMeta(key, application.OperationUnsuspend, "POST", "/api/v1/wallets/{id}/unsuspend", struct{ WalletID string }{id})
	response, err := h.services.Unsuspend(c.Context(), application.WalletCommand{Meta: meta, WalletID: id})
	if err != nil {
		return writeApplicationError(c, err)
	}
	return writeStored(c, response)
}

func (h *Handlers) GetWallet(c fiber.Ctx) error {
	id, err := walletID(c.Params("id"))
	if err != nil {
		return writeError(c, 400, "INVALID_WALLET_ID", err.Error())
	}
	view, err := h.services.GetWallet(c.Context(), id)
	if err != nil {
		return writeApplicationError(c, err)
	}
	return writeData(c, 200, view)
}

func (h *Handlers) ListLedger(c fiber.Ctx) error {
	id, err := walletID(c.Params("id"))
	if err != nil {
		return writeError(c, 400, "INVALID_WALLET_ID", err.Error())
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			return writeError(c, 400, "INVALID_LIMIT", "limit must be an integer")
		}
	}
	page, err := h.services.ListLedger(c.Context(), id, c.Query("cursor"), limit)
	if err != nil {
		return writeApplicationError(c, err)
	}
	entries := make([]fiber.Map, 0, len(page.Entries))
	for _, entry := range page.Entries {
		entries = append(entries, fiber.Map{"id": entry.ID, "operation_id": entry.OperationID, "type": entry.Type, "amount": entry.Amount.String(), "balance_after": entry.BalanceAfter.String(), "currency": entry.Currency.String(), "created_at": entry.CreatedAt})
	}
	return writeData(c, 200, fiber.Map{"entries": entries, "next_cursor": page.NextCursor})
}

func decodeStrict(c fiber.Ctx, destination any) error {
	mediaType, _, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
	if err != nil || strings.ToLower(mediaType) != fiber.MIMEApplicationJSON {
		return errors.New("Content-Type must be application/json")
	}
	decoder := json.NewDecoder(bytes.NewReader(c.Body()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func idempotencyKey(c fiber.Ctx) (string, bool) {
	key := c.Get("Idempotency-Key")
	if len(key) < 1 || len(key) > 128 {
		return "", false
	}
	for i := range key {
		if key[i] < 0x21 || key[i] > 0x7e {
			return "", false
		}
	}
	return key, true
}

func walletID(raw string) (string, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", errors.New("wallet ID must be a UUID")
	}
	return id.String(), nil
}

func mutationMeta(key string, operationType application.OperationType, method, route string, fields any) application.MutationMeta {
	canonical, _ := json.Marshal(struct {
		Method, Route string
		Fields        any
	}{method, route, fields})
	return application.MutationMeta{IdempotencyKey: key, RequestHash: sha256.Sum256(canonical), OperationType: operationType}
}

func badRequest(c fiber.Ctx, err error) error {
	return writeError(c, 400, "INVALID_REQUEST", err.Error())
}

func domainErrorCode(err error, fallback string) string {
	var domainErr *domain.DomainError
	if errors.As(err, &domainErr) {
		return domainErr.Code
	}
	return fallback
}
