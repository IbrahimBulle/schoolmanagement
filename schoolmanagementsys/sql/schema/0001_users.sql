-- +goose Up

-- ============================================
-- EXTENSIONS & SEQUENCES
-- ============================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE SEQUENCE admission_number_seq START 1;


-- ============================================
-- USERS
-- ============================================

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name TEXT NOT NULL,

    -- Admin and teacher use phone_number for login.
    -- Students use admission_number for login.
    phone_number TEXT UNIQUE,

    password_hash TEXT NOT NULL,

    role TEXT NOT NULL CHECK (
        role IN ('admin', 'teacher', 'student')
    ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- ============================================
-- CLASSES
-- ============================================

CREATE TABLE classes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name TEXT NOT NULL UNIQUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- ============================================
-- STUDENTS
-- ============================================

CREATE TABLE students (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL UNIQUE
        REFERENCES users(id) ON DELETE RESTRICT,

    class_id UUID
        REFERENCES classes(id) ON DELETE RESTRICT,

    -- Example: ADM-2026-0001
    admission_number TEXT NOT NULL UNIQUE
        DEFAULT (
            'ADM-' ||
            EXTRACT(YEAR FROM CURRENT_DATE)::TEXT ||
            '-' ||
            LPAD(nextval('admission_number_seq')::TEXT, 4, '0')
        ),

    parent_phone_number TEXT NOT NULL,

    status TEXT NOT NULL DEFAULT 'active'
        CHECK (
            status IN (
                'active',
                'inactive',
                'graduated',
                'transferred'
            )
        ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- ============================================
-- TEACHERS
-- ============================================

CREATE TABLE teachers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL UNIQUE
        REFERENCES users(id) ON DELETE RESTRICT,

    employee_number TEXT NOT NULL UNIQUE,

    status TEXT NOT NULL DEFAULT 'active'
        CHECK (
            status IN ('active', 'inactive')
        ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- ============================================
-- UNITS / SUBJECTS
-- ============================================

CREATE TABLE units (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name TEXT NOT NULL UNIQUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- ============================================
-- STUDENT UNITS
-- ============================================

CREATE TABLE student_units (
    student_id UUID NOT NULL
        REFERENCES students(id) ON DELETE RESTRICT,

    unit_id UUID NOT NULL
        REFERENCES units(id) ON DELETE RESTRICT,

    PRIMARY KEY (student_id, unit_id)
);


-- ============================================
-- TEACHING ASSIGNMENTS
-- ============================================

CREATE TABLE teaching_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    teacher_id UUID NOT NULL
        REFERENCES teachers(id) ON DELETE RESTRICT,

    class_id UUID NOT NULL
        REFERENCES classes(id) ON DELETE RESTRICT,

    unit_id UUID NOT NULL
        REFERENCES units(id) ON DELETE RESTRICT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (class_id, unit_id)
);


-- ============================================
-- ACADEMIC TERMS
-- ============================================

CREATE TABLE terms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name TEXT NOT NULL,

    year INT NOT NULL,

    start_date DATE NOT NULL,

    end_date DATE NOT NULL,

    status TEXT NOT NULL DEFAULT 'upcoming'
        CHECK (
            status IN (
                'upcoming',
                'active',
                'closed'
            )
        ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (name, year),

    CHECK (end_date > start_date),

    CONSTRAINT terms_name_check
        CHECK (
            name IN (
                'Term 1',
                'Term 2',
                'Term 3'
            )
        )
);


-- ============================================
-- MARKS
-- ============================================

CREATE TABLE marks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    student_id UUID NOT NULL
        REFERENCES students(id) ON DELETE RESTRICT,

    teaching_assignment_id UUID NOT NULL
        REFERENCES teaching_assignments(id) ON DELETE RESTRICT,

    term_id UUID NOT NULL
        REFERENCES terms(id) ON DELETE RESTRICT,

    score NUMERIC(5,2) NOT NULL
        CHECK (score >= 0 AND score <= 100),

    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (
            status IN (
                'pending',
                'approved',
                'rejected'
            )
        ),

    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    approved_at TIMESTAMPTZ,

    approved_by UUID
        REFERENCES users(id) ON DELETE RESTRICT,

    UNIQUE (
        student_id,
        teaching_assignment_id,
        term_id
    )
);


-- ============================================
-- FEE STRUCTURES
-- ============================================

CREATE TABLE fee_structures (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    class_id UUID NOT NULL
        REFERENCES classes(id) ON DELETE RESTRICT,

    term_id UUID NOT NULL
        REFERENCES terms(id) ON DELETE RESTRICT,

    name TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (class_id, term_id)
);


-- ============================================
-- FEE STRUCTURE ITEMS
-- ============================================

CREATE TABLE fee_structure_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    fee_structure_id UUID NOT NULL
        REFERENCES fee_structures(id) ON DELETE CASCADE,

    code TEXT NOT NULL,

    description TEXT NOT NULL,

    amount NUMERIC(12,2) NOT NULL
        CHECK (amount >= 0),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (fee_structure_id, code)
);


-- ============================================
-- STUDENT FEE ACCOUNTS
-- ============================================

CREATE TABLE student_fee_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    student_id UUID NOT NULL
        REFERENCES students(id) ON DELETE RESTRICT,

    fee_structure_id UUID NOT NULL
        REFERENCES fee_structures(id) ON DELETE RESTRICT,

    amount_due NUMERIC(12,2) NOT NULL
        CHECK (amount_due >= 0),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (student_id, fee_structure_id)
);


-- ============================================
-- PAYMENTS
-- ============================================

CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    student_fee_account_id UUID NOT NULL
        REFERENCES student_fee_accounts(id) ON DELETE RESTRICT,

    amount NUMERIC(12,2) NOT NULL
        CHECK (amount > 0),

    method TEXT NOT NULL
        CHECK (
            method IN (
                'mpesa',
                'cash',
                'bank'
            )
        ),

    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (
            status IN (
                'pending',
                'completed',
                'failed',
                'cancelled'
            )
        ),

    transaction_reference TEXT UNIQUE,

    phone_number TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    completed_at TIMESTAMPTZ
);


-- +goose Down

DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS student_fee_accounts;
DROP TABLE IF EXISTS fee_structure_items;
DROP TABLE IF EXISTS fee_structures;
DROP TABLE IF EXISTS marks;
DROP TABLE IF EXISTS terms;
DROP TABLE IF EXISTS teaching_assignments;
DROP TABLE IF EXISTS student_units;
DROP TABLE IF EXISTS units;
DROP TABLE IF EXISTS teachers;
DROP TABLE IF EXISTS students;
DROP TABLE IF EXISTS classes;
DROP TABLE IF EXISTS users;

DROP SEQUENCE IF EXISTS admission_number_seq;

DROP EXTENSION IF EXISTS "pgcrypto";
