CREATE TABLE IF NOT EXISTS camps (
    location_id TEXT PRIMARY KEY REFERENCES locations(id),
    progress INTEGER NOT NULL CHECK(progress > 0)
);
CREATE TABLE IF NOT EXISTS camp_stock (
    location_id TEXT NOT NULL REFERENCES camps(location_id),
    good TEXT NOT NULL,
    quantity INTEGER NOT NULL CHECK(quantity >= 0),
    PRIMARY KEY(location_id,good)
);
CREATE TABLE IF NOT EXISTS tribes (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    location_id TEXT NOT NULL REFERENCES camps(location_id),
    founder_id TEXT NOT NULL REFERENCES residents(id)
);
CREATE INDEX IF NOT EXISTS tribes_by_camp ON tribes(location_id);
CREATE TABLE IF NOT EXISTS tribe_members (
    resident_id TEXT PRIMARY KEY REFERENCES residents(id),
    tribe_id TEXT NOT NULL REFERENCES tribes(id)
);
CREATE INDEX IF NOT EXISTS members_by_tribe ON tribe_members(tribe_id);
CREATE TABLE IF NOT EXISTS agreements (
    id TEXT PRIMARY KEY,
    tribe_id TEXT NOT NULL REFERENCES tribes(id),
    text TEXT NOT NULL,
    author_id TEXT NOT NULL REFERENCES residents(id),
    created_day INTEGER NOT NULL,
    withdrawn INTEGER NOT NULL DEFAULT 0 CHECK(withdrawn IN (0,1))
);
CREATE INDEX IF NOT EXISTS agreements_by_tribe ON agreements(tribe_id);
CREATE TABLE IF NOT EXISTS endorsements (
    agreement_id TEXT NOT NULL REFERENCES agreements(id),
    resident_id TEXT NOT NULL REFERENCES residents(id),
    PRIMARY KEY(agreement_id,resident_id)
);

CREATE TABLE IF NOT EXISTS ford_posts (
    tribe TEXT PRIMARY KEY REFERENCES tribes(id),
    point_lane INTEGER NOT NULL DEFAULT 0,
    gate_lane INTEGER NOT NULL DEFAULT 1,
    shared INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS ford_wars (
    id TEXT PRIMARY KEY,
    host TEXT NOT NULL REFERENCES tribes(id),
    guest TEXT NOT NULL REFERENCES tribes(id),
    phase TEXT NOT NULL,
    day INTEGER NOT NULL,
    state TEXT NOT NULL,
    settled_event INTEGER NOT NULL DEFAULT 0
);
