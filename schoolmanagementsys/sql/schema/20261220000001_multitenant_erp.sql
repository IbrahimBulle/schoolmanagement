-- +goose Up

-- ============================================
-- PLATFORM / MULTI-SCHOOL ERP SCHEMA
-- ============================================

CREATE TABLE subscription_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    price NUMERIC(12,2) NOT NULL CHECK (price >= 0),
    billing_cycle TEXT NOT NULL DEFAULT 'monthly'
        CHECK (billing_cycle IN ('monthly', 'termly', 'yearly', 'one_time')),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE schools (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    code TEXT NOT NULL UNIQUE,
    level TEXT NOT NULL DEFAULT '',
    location TEXT NOT NULL DEFAULT '',
    contact TEXT NOT NULL DEFAULT '',
    logo TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    plan_id UUID REFERENCES subscription_plans(id) ON DELETE SET NULL,
    subscription_status TEXT NOT NULL DEFAULT 'trial'
        CHECK (subscription_status IN ('trial', 'active', 'past_due', 'cancelled')),
    subscription_started_at DATE,
    subscription_expires_at DATE,
    setup_completed BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO subscription_plans(name, description, price, billing_cycle)
VALUES
    ('Basic', 'Core school management for small schools', 5000, 'monthly'),
    ('Standard', 'Full school management with parent portal', 12000, 'monthly'),
    ('Premium', 'Multi-campus features and priority support', 25000, 'monthly');

-- Existing single-school data is assigned to its school.
-- Create the default school only when legacy data exists. A fresh database starts
-- with no schools; the superadmin creates the first school.
INSERT INTO schools(name, code, level, location, setup_completed)
SELECT 'Northstar Academy', 'northstar', 'Primary & Junior', 'Kenya', TRUE
WHERE EXISTS (SELECT 1 FROM users) OR EXISTS (SELECT 1 FROM students)
   OR EXISTS (SELECT 1 FROM teachers) OR EXISTS (SELECT 1 FROM classes);

-- ============================================
-- USERS: school scoping, extra roles, active flag
-- ============================================

ALTER TABLE users ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
ALTER TABLE users ADD COLUMN active BOOLEAN NOT NULL DEFAULT TRUE;
UPDATE users SET school_id = (SELECT id FROM schools WHERE code = 'northstar');

ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'teacher', 'student', 'superadmin'));
ALTER TABLE users ADD CONSTRAINT users_school_required_check
    CHECK (role = 'superadmin' OR school_id IS NOT NULL);

ALTER TABLE users DROP CONSTRAINT users_phone_number_key;
CREATE UNIQUE INDEX users_school_phone_key
    ON users (COALESCE(school_id, '00000000-0000-0000-0000-000000000000'::uuid), phone_number)
    WHERE phone_number IS NOT NULL;
CREATE INDEX users_school_role_idx ON users(school_id, role);

-- ============================================
-- TENANT TABLES: add school_id, backfill, enforce NOT NULL
-- ============================================

ALTER TABLE classes ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE classes SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE classes ALTER COLUMN school_id SET NOT NULL;
ALTER TABLE classes DROP CONSTRAINT classes_name_key;
CREATE UNIQUE INDEX classes_school_name_key ON classes(school_id, name);

ALTER TABLE units ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE units SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE units ALTER COLUMN school_id SET NOT NULL;
ALTER TABLE units DROP CONSTRAINT units_name_key;
CREATE UNIQUE INDEX units_school_name_key ON units(school_id, name);

ALTER TABLE terms ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE terms SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE terms ALTER COLUMN school_id SET NOT NULL;
ALTER TABLE terms DROP CONSTRAINT terms_name_year_key;
CREATE UNIQUE INDEX terms_school_name_year_key ON terms(school_id, name, year);

ALTER TABLE students ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE students SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE students ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE teachers ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE teachers SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE teachers ALTER COLUMN school_id SET NOT NULL;
ALTER TABLE teachers DROP CONSTRAINT teachers_employee_number_key;
CREATE UNIQUE INDEX teachers_school_employee_key ON teachers(school_id, employee_number);

ALTER TABLE student_units ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE student_units SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE student_units ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE teaching_assignments ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE teaching_assignments SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE teaching_assignments ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE marks ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE marks SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE marks ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE fee_structures ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE fee_structures SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE fee_structures ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE fee_structure_items ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE fee_structure_items SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE fee_structure_items ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE student_fee_accounts ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE student_fee_accounts SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE student_fee_accounts ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE payments ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE payments SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE payments ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE fee_templates ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE fee_templates SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE fee_templates ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE fee_template_items ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE fee_template_items SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE fee_template_items ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE student_fee_account_items ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE student_fee_account_items SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE student_fee_account_items ALTER COLUMN school_id SET NOT NULL;

ALTER TABLE grading_scales ADD COLUMN school_id UUID REFERENCES schools(id) ON DELETE RESTRICT;
UPDATE grading_scales SET school_id = (SELECT id FROM schools WHERE code = 'northstar');
ALTER TABLE grading_scales ALTER COLUMN school_id SET NOT NULL;
ALTER TABLE grading_scales DROP CONSTRAINT grading_scales_code_key;
CREATE UNIQUE INDEX grading_scales_school_code_key ON grading_scales(school_id, code);

CREATE INDEX classes_school_idx ON classes(school_id);
CREATE INDEX units_school_idx ON units(school_id);
CREATE INDEX terms_school_idx ON terms(school_id);
CREATE INDEX students_school_idx ON students(school_id, class_id, status);
CREATE INDEX teachers_school_idx ON teachers(school_id);
CREATE INDEX student_units_school_idx ON student_units(school_id);
CREATE INDEX teaching_assignments_school_idx ON teaching_assignments(school_id, teacher_id);
CREATE INDEX marks_school_idx ON marks(school_id, student_id);
CREATE INDEX fee_structures_school_idx ON fee_structures(school_id);
CREATE INDEX fee_structure_items_school_idx ON fee_structure_items(school_id);
CREATE INDEX student_fee_accounts_school_idx ON student_fee_accounts(school_id, student_id);
CREATE INDEX payments_school_idx ON payments(school_id, student_fee_account_id);
CREATE INDEX fee_templates_school_idx ON fee_templates(school_id);
CREATE INDEX fee_template_items_school_idx ON fee_template_items(school_id);
CREATE INDEX student_fee_account_items_school_idx ON student_fee_account_items(school_id);
CREATE INDEX grading_scales_school_idx ON grading_scales(school_id);

-- ============================================
-- STUDENT / PARENT PORTAL LINKS
-- Parents and students share the student portal role.
-- A guardian account is a role='student' user with no own student row,
-- linked to one or more students here. A student is linked to themselves.
-- ============================================

CREATE TABLE guardian_links (
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE RESTRICT,
    portal_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (portal_user_id, student_id)
);
CREATE INDEX guardian_links_school_idx ON guardian_links(school_id);
CREATE INDEX guardian_links_student_idx ON guardian_links(student_id);

-- ============================================
-- AUDIT LOG
-- ============================================

CREATE TABLE audit_logs (
    id BIGSERIAL PRIMARY KEY,
    school_id UUID REFERENCES schools(id) ON DELETE SET NULL,
    user_id UUID,
    actor_role TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL DEFAULT '',
    entity_id TEXT NOT NULL DEFAULT '',
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX audit_logs_school_created_idx ON audit_logs(school_id, created_at DESC);
CREATE INDEX audit_logs_created_idx ON audit_logs(created_at DESC);

-- ============================================
-- PLATFORM BILLING (school -> platform, separate from school fees)
-- ============================================

CREATE TABLE platform_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE RESTRICT,
    plan_id UUID REFERENCES subscription_plans(id) ON DELETE SET NULL,
    description TEXT NOT NULL DEFAULT '',
    amount NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    due_date DATE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'void')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX platform_invoices_school_idx ON platform_invoices(school_id, status);

CREATE TABLE platform_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE RESTRICT,
    invoice_id UUID REFERENCES platform_invoices(id) ON DELETE SET NULL,
    amount NUMERIC(12,2) NOT NULL CHECK (amount > 0),
    method TEXT NOT NULL DEFAULT 'cash' CHECK (method IN ('cash', 'bank', 'mpesa', 'other')),
    reference TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'completed' CHECK (status IN ('completed', 'pending', 'failed')),
    paid_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX platform_payments_school_idx ON platform_payments(school_id, paid_at DESC);

-- ============================================
-- BACKUP RECORDS
-- ============================================

CREATE TABLE backup_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    scope TEXT NOT NULL CHECK (scope IN ('platform', 'school')),
    school_id UUID REFERENCES schools(id) ON DELETE SET NULL,
    filename TEXT NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'completed' CHECK (status IN ('completed', 'failed')),
    error_message TEXT NOT NULL DEFAULT '',
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================
-- SESSION / LOGIN AUDIT SUPPORT
-- ============================================

CREATE TABLE login_events (
    id BIGSERIAL PRIMARY KEY,
    school_id UUID REFERENCES schools(id) ON DELETE SET NULL,
    user_id UUID,
    success BOOLEAN NOT NULL,
    identifier TEXT NOT NULL DEFAULT '',
    ip TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX login_events_created_idx ON login_events(created_at DESC);
