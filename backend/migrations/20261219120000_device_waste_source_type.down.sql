UPDATE waste.clinical_waste_logs
SET source_type = 'MANUAL_TPS_ENTRY'
WHERE source_type = 'DEVICE_RETIREMENT';

ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_source_type_check;

ALTER TABLE waste.clinical_waste_logs
    ADD CONSTRAINT clinical_waste_logs_source_type_check
    CHECK (source_type IN (
        'STOCK_WRITE_OFF',
        'CLINICAL_TREATMENT',
        'MANUAL_TPS_ENTRY',
        'EMPTY_VIAL_COLLECTION'
    ));
