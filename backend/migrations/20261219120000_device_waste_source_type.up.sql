-- Allow device retirement (e-waste / B3) to be recorded in the clinical waste
-- ledger. The previous CHECK only covered consumable write-offs and treatment.

ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_source_type_check;

ALTER TABLE waste.clinical_waste_logs
    ADD CONSTRAINT clinical_waste_logs_source_type_check
    CHECK (source_type IN (
        'STOCK_WRITE_OFF',
        'CLINICAL_TREATMENT',
        'MANUAL_TPS_ENTRY',
        'EMPTY_VIAL_COLLECTION',
        'DEVICE_RETIREMENT'
    ));
