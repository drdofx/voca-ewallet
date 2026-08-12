CREATE TABLE wallets (
    id CHAR(36) NOT NULL,
    owner_id VARCHAR(128) NOT NULL,
    currency CHAR(3) NOT NULL,
    balance DECIMAL(20,2) NOT NULL DEFAULT 0.00,
    status VARCHAR(16) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_wallets_owner_currency (owner_id, currency),
    CONSTRAINT chk_wallets_currency CHECK (currency REGEXP '^[A-Z]{3}$'),
    CONSTRAINT chk_wallets_balance CHECK (balance >= 0),
    CONSTRAINT chk_wallets_status CHECK (status IN ('ACTIVE', 'SUSPENDED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
