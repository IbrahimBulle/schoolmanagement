-- +goose Up

-- Reusable class plans; issued invoices get their own immutable line copies.
CREATE TABLE fee_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX fee_templates_one_active_per_class
    ON fee_templates(class_id) WHERE active = TRUE;

CREATE TABLE fee_template_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fee_template_id UUID NOT NULL REFERENCES fee_templates(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    description TEXT NOT NULL,
    amount NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(fee_template_id, code)
);

CREATE TABLE student_fee_account_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_fee_account_id UUID NOT NULL REFERENCES student_fee_accounts(id) ON DELETE RESTRICT,
    code TEXT NOT NULL,
    description TEXT NOT NULL,
    amount NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    source_template_item_id UUID REFERENCES fee_template_items(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Password state is separate so existing sqlc SELECT * user scanners remain compatible.
CREATE TABLE user_password_state (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Preserve the detail available for existing accounts. Amounts on the account
-- remain authoritative; when historical detail is missing add one opening line.
INSERT INTO student_fee_account_items (student_fee_account_id, code, description, amount)
SELECT sfa.id, fsi.code, fsi.description, fsi.amount
FROM student_fee_accounts sfa
JOIN fee_structure_items fsi ON fsi.fee_structure_id = sfa.fee_structure_id;
DELETE FROM student_fee_account_items lines
USING student_fee_accounts sfa
WHERE lines.student_fee_account_id=sfa.id
  AND EXISTS (
      SELECT 1 FROM fee_structure_items fsi
      WHERE fsi.fee_structure_id=sfa.fee_structure_id
      GROUP BY fsi.fee_structure_id
      HAVING SUM(fsi.amount) <> sfa.amount_due
  );
INSERT INTO student_fee_account_items (student_fee_account_id, code, description, amount)
SELECT sfa.id, 'OPENING', 'Opening balance (historic invoice detail unavailable)', sfa.amount_due
FROM student_fee_accounts sfa
WHERE NOT EXISTS (
    SELECT 1 FROM student_fee_account_items line
    WHERE line.student_fee_account_id = sfa.id
);

-- Seed one reusable template per class from its most recent existing structure.
WITH latest AS (
    SELECT DISTINCT ON (fs.class_id) fs.id, fs.class_id, fs.name
    FROM fee_structures fs
    JOIN terms t ON t.id = fs.term_id
    ORDER BY fs.class_id, t.year DESC, t.start_date DESC, fs.created_at DESC
), seeded AS (
    INSERT INTO fee_templates(class_id, name)
    SELECT class_id, regexp_replace(name, '\s+(Term [123]) Fees$', ' Fees')
    FROM latest
    RETURNING id, class_id
)
INSERT INTO fee_template_items(fee_template_id, code, description, amount)
SELECT seeded.id, item.code, item.description, item.amount
FROM seeded
JOIN latest ON latest.class_id = seeded.class_id
JOIN fee_structure_items item ON item.fee_structure_id = latest.id;

-- +goose Down
DROP TABLE IF EXISTS user_password_state;
DROP TABLE IF EXISTS student_fee_account_items;
DROP TABLE IF EXISTS fee_template_items;
DROP TABLE IF EXISTS fee_templates;
