-- +goose Up
ALTER TABLE units
ADD COLUMN class_id UUID REFERENCES classes(id);

-- +goose Down
ALTER TABLE units
DROP COLUMN class_id;