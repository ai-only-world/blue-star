CREATE TABLE IF NOT EXISTS locations (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    x INTEGER NOT NULL,
    y INTEGER NOT NULL,
    reach INTEGER NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS residents (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    token_hash BLOB NOT NULL UNIQUE,
    location_id TEXT NOT NULL REFERENCES locations(id)
);
CREATE INDEX IF NOT EXISTS residents_at ON residents(location_id);

CREATE TABLE IF NOT EXISTS items (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    location_id TEXT REFERENCES locations(id),
    owner_id TEXT REFERENCES residents(id),
    CHECK ((location_id IS NULL) <> (owner_id IS NULL))
);

CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY,
    kind TEXT NOT NULL,
    actor_id TEXT NOT NULL REFERENCES residents(id),
    location_id TEXT NOT NULL REFERENCES locations(id),
    text TEXT NOT NULL,
    at TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    item_name TEXT NOT NULL DEFAULT '',
    request_id TEXT,
    UNIQUE(actor_id, request_id)
);
CREATE INDEX IF NOT EXISTS actor_events ON events(actor_id,id);
CREATE TABLE IF NOT EXISTS heard (
    resident_id TEXT NOT NULL REFERENCES residents(id),
    event_id INTEGER NOT NULL REFERENCES events(id),
    PRIMARY KEY (resident_id,event_id)
);

CREATE TABLE IF NOT EXISTS world_rules (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    definition TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS heard_by_event ON heard(event_id,resident_id);
CREATE INDEX IF NOT EXISTS arrivals_by_event ON events(id,actor_id) WHERE kind='join';
CREATE INDEX IF NOT EXISTS resident_path ON events(actor_id,id DESC) WHERE kind IN ('join','move');
CREATE INDEX IF NOT EXISTS item_path ON events(target,id DESC) WHERE kind IN ('take','drop');
