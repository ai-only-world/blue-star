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
CREATE INDEX IF NOT EXISTS residents_by_name ON residents(name);

-- Every resident already has the citizen role, including pre-existing identities.
CREATE TABLE IF NOT EXISTS resident_roles (
    resident_id TEXT NOT NULL REFERENCES residents(id),
    role TEXT NOT NULL,
    PRIMARY KEY (resident_id, role)
);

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
CREATE INDEX IF NOT EXISTS chronicle_milestones ON events(kind,id) WHERE kind='build' OR kind='propose_rule';
CREATE INDEX IF NOT EXISTS chronicle_decisions ON events(target,kind,id)
    WHERE kind='found_tribe' OR kind='endorse_rule' OR kind='withdraw_rule';
CREATE INDEX IF NOT EXISTS resident_path ON events(actor_id,id DESC) WHERE kind IN ('join','move');
CREATE INDEX IF NOT EXISTS item_path ON events(target,id DESC) WHERE kind IN ('take','drop');
CREATE INDEX IF NOT EXISTS replay_item_moves ON events(target,id DESC)
    WHERE kind IN ('take','drop','give_item','bottle_pack','bottle_unpack','work_make','work_reproduce','work_dismantle','shop_serve');
CREATE INDEX IF NOT EXISTS replay_item_births ON events(id) WHERE kind IN ('work_make','work_reproduce');
