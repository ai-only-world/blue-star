-- An invitation only becomes a shared undertaking once the named guest accepts.
CREATE TABLE IF NOT EXISTS river_pairs (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('shop','trip','swapday')),
    host TEXT NOT NULL REFERENCES residents(id),
    guest TEXT NOT NULL REFERENCES residents(id) CHECK (host <> guest),
    place TEXT NOT NULL REFERENCES locations(id),
    phase TEXT NOT NULL CHECK (phase IN ('pending','active','declined','ended','arrived')),
    created_day INTEGER NOT NULL,
    start_day INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS river_pairs_host ON river_pairs(host,kind,phase);
CREATE INDEX IF NOT EXISTS river_pairs_guest ON river_pairs(guest,kind,phase);
CREATE INDEX IF NOT EXISTS river_pairs_place ON river_pairs(place,kind,phase);

CREATE TABLE IF NOT EXISTS river_stalls (
    pair_id TEXT PRIMARY KEY REFERENCES river_pairs(id),
    name TEXT NOT NULL,
    keeper TEXT NOT NULL REFERENCES residents(id)
);
CREATE TABLE IF NOT EXISTS river_stock (
    stall TEXT NOT NULL REFERENCES river_stalls(pair_id),
    good TEXT NOT NULL,
    units INTEGER NOT NULL CHECK (units >= 0),
    PRIMARY KEY (stall,good)
);
CREATE TABLE IF NOT EXISTS river_orders (
    id TEXT PRIMARY KEY,
    stall TEXT NOT NULL REFERENCES river_stalls(pair_id),
    customer TEXT NOT NULL REFERENCES residents(id),
    good TEXT NOT NULL,
    payment TEXT NOT NULL,
    payment_name TEXT NOT NULL,
    credit INTEGER NOT NULL CHECK (credit IN (0,1)),
    phase TEXT NOT NULL CHECK (phase IN ('pending','declined','debt','paid')),
    day INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS river_open_order ON river_orders(stall,customer) WHERE phase='pending';
CREATE INDEX IF NOT EXISTS river_orders_stall ON river_orders(stall,phase);

CREATE TABLE IF NOT EXISTS river_trips (
    pair_id TEXT PRIMARY KEY REFERENCES river_pairs(id),
    destination TEXT NOT NULL REFERENCES locations(id),
    proposed TEXT REFERENCES locations(id),
    proposed_by TEXT REFERENCES residents(id),
    waiting TEXT REFERENCES residents(id),
    meeting_place TEXT REFERENCES locations(id),
    wait_day INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS river_swaps (
    pair_id TEXT PRIMARY KEY REFERENCES river_pairs(id),
    host_duty TEXT NOT NULL,
    guest_duty TEXT NOT NULL DEFAULT '',
    start_cursor INTEGER NOT NULL DEFAULT 0,
    report_day INTEGER NOT NULL DEFAULT 0,
    end_cursor INTEGER,
    host_report TEXT NOT NULL DEFAULT '',
    guest_report TEXT NOT NULL DEFAULT ''
);
