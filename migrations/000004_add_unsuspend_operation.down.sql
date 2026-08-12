DELETE FROM operations WHERE operation_type = 'UNSUSPEND';

ALTER TABLE operations
    DROP CHECK chk_operations_type,
    ADD CONSTRAINT chk_operations_type CHECK (operation_type IN ('CREATE_WALLET', 'TOPUP', 'PAYMENT', 'TRANSFER', 'SUSPEND'));
