CREATE TABLE ledger_entries (
    id CHAR(36) NOT NULL,
    operation_id CHAR(36) NOT NULL,
    wallet_id CHAR(36) NOT NULL,
    entry_type VARCHAR(32) NOT NULL,
    amount DECIMAL(20,2) NOT NULL,
    balance_after DECIMAL(20,2) NOT NULL,
    currency CHAR(3) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_ledger_operation_wallet_type (operation_id, wallet_id, entry_type),
    KEY idx_ledger_wallet_created_id (wallet_id, created_at, id),
    CONSTRAINT fk_ledger_operation FOREIGN KEY (operation_id) REFERENCES operations (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CONSTRAINT fk_ledger_wallet FOREIGN KEY (wallet_id) REFERENCES wallets (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CONSTRAINT chk_ledger_entry_type CHECK (entry_type IN ('TOPUP', 'PAYMENT', 'TRANSFER_OUT', 'TRANSFER_IN')),
    CONSTRAINT chk_ledger_amount CHECK (amount <> 0),
    CONSTRAINT chk_ledger_balance_after CHECK (balance_after >= 0),
    CONSTRAINT chk_ledger_currency CHECK (currency REGEXP '^[A-Z]{3}$')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
