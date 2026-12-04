-- =============================================================================
-- LIGHTWEIGHT AUDIT LOG: PACKAGE & MEMBERSHIP (BENEFITS + CHOICE ITEMS)
-- =============================================================================

CREATE TABLE logs.catalog_structure_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    domain_type VARCHAR(20) NOT NULL CHECK (domain_type IN ('PACKAGE', 'MEMBERSHIP')),
    parent_id INT NOT NULL,                                     -- package_id atau membership_id
    target_level VARCHAR(20) NOT NULL CHECK (target_level IN ('BENEFIT', 'ITEM')),
    target_id INT,                                              -- id benefit atau id item
    action_type VARCHAR(20) NOT NULL CHECK (action_type IN ('ADD', 'UPDATE', 'REMOVE')),
    summary TEXT NOT NULL,                                      -- Ringkasan siap tampil di UI
    old_data JSONB,
    new_data JSONB,
    changed_by_user_id UUID REFERENCES iam.users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_logs_catalog_struct_lookup
    ON logs.catalog_structure_histories (domain_type, parent_id, changed_at DESC);

-- =============================================================================
-- SINGLE GENERIC TRIGGER FUNCTION UNTUK 4 TABEL ANAK
-- =============================================================================
CREATE OR REPLACE FUNCTION logs.fn_log_catalog_structure_change()
RETURNS TRIGGER AS $$
DECLARE
    v_domain TEXT := TG_ARGV[0];       -- 'PACKAGE' | 'MEMBERSHIP'
    v_level  TEXT := TG_ARGV[1];       -- 'BENEFIT' | 'ITEM'
    v_old JSONB := CASE WHEN TG_OP IN ('UPDATE', 'DELETE') THEN to_jsonb(OLD) ELSE NULL END;
    v_new JSONB := CASE WHEN TG_OP IN ('INSERT', 'UPDATE') THEN to_jsonb(NEW) ELSE NULL END;
    v_rec JSONB := COALESCE(v_new, v_old);
    v_action VARCHAR(20);
    v_parent_id INT;
    v_item_name TEXT;
    v_summary TEXT;
    v_actor_id UUID;
BEGIN
    -- 1. Abaikan UPDATE jika hanya timestamp/aktor yang berubah
    IF TG_OP = 'UPDATE' THEN
        IF (v_old - 'updated_at' - 'updated_by_user_id')
           IS NOT DISTINCT FROM
           (v_new - 'updated_at' - 'updated_by_user_id') THEN
            RETURN NEW;
        END IF;
    END IF;

    -- 2. Tentukan action_type (soft-delete is_active = false dicatat sebagai REMOVE)
    IF TG_OP = 'INSERT' THEN
        v_action := 'ADD';
    ELSIF TG_OP = 'DELETE' THEN
        v_action := 'REMOVE';
    ELSIF (v_old->>'is_active')::BOOLEAN = true AND (v_new->>'is_active')::BOOLEAN = false THEN
        v_action := 'REMOVE';
    ELSE
        v_action := 'UPDATE';
    END IF;

    -- 3. Resolve parent_id (package_id atau membership_id) & ringkasan teks
    IF v_level = 'BENEFIT' THEN
        v_parent_id := COALESCE((v_rec->>'package_id')::INT, (v_rec->>'membership_id')::INT);

        IF v_action = 'ADD' THEN
            v_summary := format('Tambah benefit "%s" (kuota: %s)',
                v_new->>'name',
                COALESCE(v_new->>'quota_quantity', v_new->>'quota_per_cycle'));
        ELSIF v_action = 'REMOVE' THEN
            v_summary := format('Hapus benefit "%s"', v_old->>'name');
        ELSE
            v_summary := format('Ubah benefit "%s" (kuota: %s -> %s, alokasi: %s -> %s)',
                v_new->>'name',
                COALESCE(v_old->>'quota_quantity', v_old->>'quota_per_cycle'),
                COALESCE(v_new->>'quota_quantity', v_new->>'quota_per_cycle'),
                v_old->>'allocated_price_per_quota',
                v_new->>'allocated_price_per_quota');
        END IF;

    ELSE -- v_level = 'ITEM'
        IF v_domain = 'PACKAGE' THEN
            SELECT package_id INTO v_parent_id
            FROM master.package_benefits
            WHERE id = (v_rec->>'package_benefit_id')::INT;
        ELSE
            SELECT membership_id INTO v_parent_id
            FROM master.membership_benefits
            WHERE id = (v_rec->>'membership_benefit_id')::INT;
        END IF;

        -- Jika parent ikut terhapus karena ON DELETE CASCADE pada package/membership, lewati log anak
        IF v_parent_id IS NULL THEN
            RETURN COALESCE(NEW, OLD);
        END IF;

        IF (v_rec->>'item_type') = 'TREATMENT' THEN
            SELECT name INTO v_item_name FROM master.treatments WHERE id = (v_rec->>'treatment_id')::INT;
        ELSE
            SELECT name INTO v_item_name FROM master.products WHERE id = (v_rec->>'product_id')::INT;
        END IF;
        v_item_name := COALESCE(v_item_name, 'Item #' || (v_rec->>'id'));

        IF v_action = 'ADD' THEN
            v_summary := format('Tambah opsi "%s" (bobot kuota: %s)', v_item_name, v_new->>'quota_weight');
        ELSIF v_action = 'REMOVE' THEN
            v_summary := format('Hapus opsi "%s"', v_item_name);
        ELSE
            v_summary := format('Ubah opsi "%s" (bobot kuota: %s -> %s)',
                v_item_name, v_old->>'quota_weight', v_new->>'quota_weight');
        END IF;
    END IF;

    -- 4. Ambil actor UUID jika tersedia dari kolom atau session setting (tanpa wajib alter tabel anak)
    v_actor_id := COALESCE(
        NULLIF(v_rec->>'updated_by_user_id', '')::UUID,
        NULLIF(current_setting('app.current_user_id', true), '')::UUID
    );

    INSERT INTO logs.catalog_structure_histories (
        domain_type, parent_id, target_level, target_id,
        action_type, summary, old_data, new_data, changed_by_user_id
    ) VALUES (
        v_domain, v_parent_id, v_level, (v_rec->>'id')::INT,
        v_action, v_summary, v_old, v_new, v_actor_id
    );

    RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;

-- Pasang trigger ke 4 tabel anak
CREATE TRIGGER trg_package_benefits_history
    AFTER INSERT OR UPDATE OR DELETE ON master.package_benefits
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_catalog_structure_change('PACKAGE', 'BENEFIT');

CREATE TRIGGER trg_package_benefit_items_history
    AFTER INSERT OR UPDATE OR DELETE ON master.package_benefit_items
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_catalog_structure_change('PACKAGE', 'ITEM');

CREATE TRIGGER trg_membership_benefits_history
    AFTER INSERT OR UPDATE OR DELETE ON master.membership_benefits
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_catalog_structure_change('MEMBERSHIP', 'BENEFIT');

CREATE TRIGGER trg_membership_benefit_items_history
    AFTER INSERT OR UPDATE OR DELETE ON master.membership_benefit_items
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_catalog_structure_change('MEMBERSHIP', 'ITEM');