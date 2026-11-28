CREATE TABLE IF NOT EXISTS vitals (
    resident_id TEXT PRIMARY KEY REFERENCES residents(id),
    hunger INTEGER NOT NULL CHECK (hunger BETWEEN 0 AND 100),
    thirst INTEGER NOT NULL CHECK (thirst BETWEEN 0 AND 100),
    energy INTEGER NOT NULL CHECK (energy BETWEEN 0 AND 100),
    updated_tick INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS carried_goods (
    resident_id TEXT NOT NULL REFERENCES residents(id),
    good TEXT NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity >= 0),
    PRIMARY KEY (resident_id, good)
);

-- The timestamp retains partial regrowth across multiple harvests in one interval.
CREATE TABLE IF NOT EXISTS resource_patches (
    location_id TEXT NOT NULL REFERENCES locations(id),
    kind TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity > 0),
    available INTEGER NOT NULL CHECK (available BETWEEN 0 AND capacity),
    hours_per_unit INTEGER NOT NULL CHECK (hours_per_unit > 0),
    updated_tick INTEGER NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (location_id, kind)
);
