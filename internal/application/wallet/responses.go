package wallet

import (
	"encoding/json"
	"errors"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

func walletResponse(status int, operationID string, wallet *domain.Wallet) StoredResponse {
	return jsonResponse(status, map[string]any{"data": map[string]string{
		"operation_id": operationID,
		"wallet_id":    wallet.ID(),
		"owner_id":     wallet.OwnerID(),
		"balance":      wallet.Balance().String(),
		"currency":     wallet.Currency().String(),
		"status":       string(wallet.Status()),
	}})
}

func businessErrorResponse(err error) (StoredResponse, bool) {
	var domainErr *domain.DomainError
	if errors.As(err, &domainErr) {
		return errorResponse(422, domainErr.Code, domainErr.Message), true
	}
	if errors.Is(err, ErrWalletNotFound) {
		return errorResponse(404, "WALLET_NOT_FOUND", "wallet was not found"), true
	}
	if errors.Is(err, ErrWalletAlreadyExists) {
		return errorResponse(409, "WALLET_ALREADY_EXISTS", "wallet already exists for owner and currency"), true
	}
	return StoredResponse{}, false
}

func errorResponse(status int, code, message string) StoredResponse {
	return jsonResponse(status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func jsonResponse(status int, value any) StoredResponse {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return StoredResponse{Status: status, Body: body}
}
