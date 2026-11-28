CREATE TABLE IF NOT EXISTS timelines (
    id TEXT PRIMARY KEY, creator TEXT NOT NULL REFERENCES residents(id), request_id TEXT NOT NULL,
    place TEXT NOT NULL REFERENCES locations(id), created_day INTEGER NOT NULL,
    phase TEXT NOT NULL CHECK(phase IN ('enrolling','running','finished','cancelled')),
    start_ms INTEGER NOT NULL DEFAULT 0, end_ms INTEGER NOT NULL DEFAULT 0,
    start_day INTEGER NOT NULL DEFAULT 0, end_day INTEGER NOT NULL DEFAULT 0,
    cursor INTEGER NOT NULL DEFAULT 0, day_seconds INTEGER NOT NULL DEFAULT 0,
    UNIQUE(creator,request_id)
);
CREATE INDEX IF NOT EXISTS timelines_phase ON timelines(phase,end_ms);
CREATE TABLE IF NOT EXISTS timeline_members (
    experiment TEXT NOT NULL REFERENCES timelines(id), resident TEXT NOT NULL REFERENCES residents(id),
    ready_event INTEGER NOT NULL, ready_pet INTEGER NOT NULL, ready_bottle INTEGER NOT NULL,
    checkpoint TEXT NOT NULL, key_a BLOB NOT NULL, key_b BLOB NOT NULL,
    PRIMARY KEY (experiment,resident)
);
-- A desk-pet instruction or a draft bottle can change private state without
-- creating a publicly visible action. Both must invalidate a prior readiness.
CREATE VIEW IF NOT EXISTS timeline_readiness AS
    SELECT r.id AS resident,
           (SELECT coalesce(max(e.id),0) FROM events e WHERE e.actor_id=r.id) AS last_event,
           coalesce(p.revision,0) AS pet_revision,
           (SELECT count(*) FROM bottle_receipts b WHERE b.resident=r.id) AS bottle_revision
    FROM residents r LEFT JOIN pet_profiles p ON p.resident_id=r.id;

-- Once an experiment ends, retain only its public differences and action receipts.
CREATE TABLE IF NOT EXISTS timeline_positions (
    experiment TEXT NOT NULL REFERENCES timelines(id), lane TEXT NOT NULL, residents TEXT NOT NULL,
    PRIMARY KEY (experiment,lane)
);
CREATE TABLE IF NOT EXISTS timeline_history (
    experiment TEXT NOT NULL REFERENCES timelines(id), lane TEXT NOT NULL,
    event_id INTEGER NOT NULL, event TEXT NOT NULL,
    PRIMARY KEY (experiment,lane,event_id)
);
CREATE TABLE IF NOT EXISTS timeline_turns (
    experiment TEXT NOT NULL, lane TEXT NOT NULL, resident TEXT NOT NULL,
    request_id TEXT NOT NULL, digest BLOB NOT NULL, result TEXT NOT NULL,
    PRIMARY KEY (experiment,lane,resident,request_id)
);
