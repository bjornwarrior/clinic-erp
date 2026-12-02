-- =============================================================================
-- SKEMA IAM — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready (Hybrid INT / BIGINT & UUID)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS iam;


-- -----------------------------------------------------------------------------
-- 3. IDENTITY & ACCESS MANAGEMENT (IAM) & RBAC
-- -----------------------------------------------------------------------------

-- 3.1 Kredensial & identitas pengguna (UUID mencegah enumerasi ID pada API)
CREATE TABLE iam.users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id INT,                                    -- soft link ke hr.employees (INT)
    username VARCHAR(50) NOT NULL UNIQUE,
    email VARCHAR(150) NOT NULL UNIQUE,
    phone VARCHAR(30),
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(200) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    must_change_password BOOLEAN NOT NULL DEFAULT true,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX uq_users_active_employee_id
    ON iam.users(employee_id)
    WHERE employee_id IS NOT NULL AND deleted_at IS NULL;

-- 3.2 iam peran pengguna
CREATE TABLE iam.roles (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,                   -- e.g., SUPER_ADMIN, BRANCH_MGR, CASHIER, DOCTOR
    name VARCHAR(100) NOT NULL,
    data_scope VARCHAR(20) NOT NULL DEFAULT 'OUTLET'
        CHECK (data_scope IN ('GLOBAL', 'OUTLET', 'SELF')),
    max_active_sessions INT DEFAULT NULL
        CHECK (max_active_sessions IS NULL OR max_active_sessions > 0),
    description TEXT,
    is_system BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3.3 iam hak akses granular (Module : Resource : Action)
CREATE TABLE iam.permissions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(100) NOT NULL UNIQUE,                  -- Format: 'module:resource:action'
    module VARCHAR(50) NOT NULL,
    resource VARCHAR(50) NOT NULL,
    action VARCHAR(30) NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (module, resource, action)
);

-- 3.4 Penugasan Role ke User per Cabang (outlet_id NULL = Tingkat Pusat / HQ)
CREATE TABLE iam.user_roles (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES iam.users(id) ON DELETE CASCADE,
    role_id INT NOT NULL REFERENCES iam.roles(id) ON DELETE CASCADE,
    outlet_id INT REFERENCES iam.outlets(id) ON DELETE RESTRICT,
    assigned_by UUID REFERENCES iam.users(id) ON DELETE SET NULL,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_user_role_outlet UNIQUE NULLS NOT DISTINCT (user_id, role_id, outlet_id)
);

-- 3.5 Matriks Role <-> Permission
CREATE TABLE iam.role_permissions (
    role_id INT NOT NULL REFERENCES iam.roles(id) ON DELETE CASCADE,
    permission_id INT NOT NULL REFERENCES iam.permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

-- 3.6 Manajemen Sesi & Refresh Token (UUID untuk Session ID pada JWT)
CREATE TABLE iam.user_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES iam.users(id) ON DELETE CASCADE,
    refresh_token_hash VARCHAR(255) NOT NULL UNIQUE,
    device_info VARCHAR(255),
    user_agent TEXT,
    ip_address INET,
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);


CREATE INDEX IF NOT EXISTS idx_user_roles_user ON iam.user_roles(user_id);
CREATE INDEX IF NOT EXISTS idx_user_roles_role ON iam.user_roles(role_id);
CREATE INDEX IF NOT EXISTS idx_user_roles_outlet ON iam.user_roles(outlet_id) WHERE outlet_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_role_permissions_role ON iam.role_permissions(role_id);
CREATE INDEX IF NOT EXISTS idx_user_sessions_active ON iam.user_sessions(user_id) WHERE revoked_at IS NULL;
