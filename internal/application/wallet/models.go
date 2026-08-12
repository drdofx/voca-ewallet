package wallet

import (
	"encoding/json"
	"time"
)

type OperationType string

const (
	OperationCreateWallet OperationType = "CREATE_WALLET"
	OperationTopUp        OperationType = "TOPUP"
	OperationPayment      OperationType = "PAYMENT"
	OperationTransfer     OperationType = "TRANSFER"
	OperationSuspend      OperationType = "SUSPEND"
	OperationUnsuspend    OperationType = "UNSUSPEND"
)

type Operation struct {
	ID             string
	IdempotencyKey string
	RequestHash    [32]byte
	Type           OperationType
	CreatedAt      time.Time
}

type ReservationState uint8

const (
	ReservationNew ReservationState = iota + 1
	ReservationExistingSameRequest
	ReservationExistingConflict
)

type Reservation struct {
	State    ReservationState
	Response StoredResponse
}

type StoredResponse struct {
	Status   int
	Body     json.RawMessage
	Replayed bool `json:"-"`
}

type LedgerCursor struct {
	CreatedAt time.Time
	ID        string
}
