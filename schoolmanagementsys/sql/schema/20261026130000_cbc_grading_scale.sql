-- +goose Up

CREATE TABLE grading_scales (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    performance_level TEXT NOT NULL,
    min_score INT NOT NULL CHECK (min_score BETWEEN 0 AND 100),
    max_score INT NOT NULL CHECK (max_score BETWEEN min_score AND 100),
    points INT NOT NULL CHECK (points BETWEEN 1 AND 8),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO grading_scales(code, performance_level, min_score, max_score, points)
VALUES
    ('EE1', 'Exceeding Expectation', 90, 100, 8),
    ('EE2', 'Exceeding Expectation', 75, 89, 7),
    ('ME1', 'Meeting Expectation', 58, 74, 6),
    ('ME2', 'Meeting Expectation', 41, 57, 5),
    ('AE1', 'Approaching Expectation', 31, 40, 4),
    ('AE2', 'Approaching Expectation', 21, 30, 3),
    ('BE1', 'Below Expectation', 11, 20, 2),
    ('BE2', 'Below Expectation', 0, 10, 1);

-- +goose Down
DROP TABLE IF EXISTS grading_scales;
