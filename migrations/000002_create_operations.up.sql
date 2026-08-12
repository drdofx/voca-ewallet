CREATE TABLE operations (
    id CHAR(36) NOT NULL,
    idempotency_key VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_hash BINARY(32) NOT NULL,
    operation_type VARCHAR(32) NOT NULL,
    response_status SMALLINT UNSIGNED NULL,
    response_body JSON NULL,
    created_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_operations_idempotency_key (idempotency_key),
    CONSTRAINT chk_operations_type CHECK (operation_type IN ('CREATE_WALLET', 'TOPUP', 'PAYMENT', 'TRANSFER', 'SUSPEND')),
    CONSTRAINT chk_operations_response_status CHECK (response_status IS NULL OR response_status BETWEEN 100 AND 599)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
