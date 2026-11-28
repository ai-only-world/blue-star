CREATE TABLE IF NOT EXISTS pet_profiles (
    resident_id TEXT PRIMARY KEY REFERENCES residents(id),
    save TEXT NOT NULL,
    revision INTEGER NOT NULL,
    runner_hash BLOB,
    runner_until INTEGER NOT NULL DEFAULT 0,
    next_turn INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS pet_pairings (
    resident_id TEXT PRIMARY KEY REFERENCES residents(id),
    code_hash BLOB NOT NULL UNIQUE,
    expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS pet_devices (
    token_hash BLOB PRIMARY KEY,
    resident_id TEXT NOT NULL REFERENCES residents(id),
    pairing_hash BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS pet_receipts (
    resident_id TEXT NOT NULL REFERENCES residents(id),
    request_id TEXT NOT NULL,
    command TEXT NOT NULL,
    PRIMARY KEY(resident_id,request_id)
);
