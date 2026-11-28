-- Keep the design across handoffs. A bottle, gift, or other custodian can
-- temporarily remove an item from the ordinary items table.
CREATE TABLE IF NOT EXISTS work_pieces (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    maker TEXT NOT NULL REFERENCES residents(id),
    method TEXT NOT NULL CHECK(method IN ('lash','weave','stack')),
    wood INTEGER NOT NULL CHECK(wood BETWEEN 1 AND 8),
    fiber INTEGER NOT NULL CHECK(fiber BETWEEN 1 AND 8),
    cargo INTEGER NOT NULL DEFAULT 0 CHECK(cargo BETWEEN 0 AND 16),
    trial INTEGER,
    passed INTEGER NOT NULL DEFAULT 0,
    parent TEXT REFERENCES work_pieces(id),
    day INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS work_lessons (
    id TEXT PRIMARY KEY,
    piece TEXT NOT NULL REFERENCES work_pieces(id),
    teacher TEXT NOT NULL REFERENCES residents(id),
    learner TEXT NOT NULL REFERENCES residents(id),
    state TEXT NOT NULL CHECK(state IN ('asked','hint','taught','closed')),
    hint TEXT NOT NULL DEFAULT '',
    -- A demonstration captures the exact recipe taught that day.
    wood INTEGER NOT NULL DEFAULT 0,
    fiber INTEGER NOT NULL DEFAULT 0,
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL,
    UNIQUE(piece,teacher,learner)
);
CREATE INDEX IF NOT EXISTS work_lessons_of_learner ON work_lessons(learner,day DESC);
CREATE INDEX IF NOT EXISTS work_lessons_of_teacher ON work_lessons(teacher,day DESC);
