CREATE TABLE IF NOT EXISTS resident_fates (
    resident TEXT PRIMARY KEY REFERENCES residents(id),
    notice INTEGER NOT NULL REFERENCES events(id),
    rounds INTEGER NOT NULL DEFAULT 0 CHECK(rounds BETWEEN 0 AND 6),
    last_tick INTEGER NOT NULL,
    death INTEGER UNIQUE REFERENCES events(id)
);
CREATE VIEW IF NOT EXISTS living_residents AS SELECT r.rowid AS rowid,r.* FROM residents r
    WHERE NOT EXISTS(SELECT 1 FROM resident_fates f WHERE f.resident=r.id AND f.death IS NOT NULL);

CREATE TABLE IF NOT EXISTS river_contacts (
    first TEXT NOT NULL REFERENCES residents(id), second TEXT NOT NULL REFERENCES residents(id),
    encounter INTEGER NOT NULL REFERENCES events(id),
    PRIMARY KEY(first,second), CHECK(first<second)
);
CREATE INDEX IF NOT EXISTS river_contacts_second ON river_contacts(second);

CREATE TABLE IF NOT EXISTS bequests (
    id TEXT PRIMARY KEY, author TEXT NOT NULL REFERENCES residents(id),
    recipient TEXT REFERENCES residents(id), note TEXT NOT NULL, place TEXT NOT NULL REFERENCES locations(id),
    stage TEXT NOT NULL CHECK(stage IN ('sealed','ready','claimed','recalled'))
);
CREATE INDEX IF NOT EXISTS bequests_author ON bequests(author,stage);
CREATE INDEX IF NOT EXISTS bequests_at ON bequests(place,stage);
CREATE TABLE IF NOT EXISTS estate_supplies (
    author TEXT NOT NULL REFERENCES residents(id), good TEXT NOT NULL, units INTEGER NOT NULL CHECK(units>0),
    PRIMARY KEY(author,good)
);

CREATE TABLE IF NOT EXISTS desktop_visits (
    id TEXT PRIMARY KEY, guest TEXT NOT NULL REFERENCES residents(id), host TEXT NOT NULL REFERENCES residents(id),
    guest_device BLOB NOT NULL, host_device BLOB, phase TEXT NOT NULL CHECK(phase IN ('knocking','visiting','ended')),
    guest_until INTEGER NOT NULL, host_until INTEGER NOT NULL,
    meeting TEXT NOT NULL DEFAULT '', shown_item TEXT NOT NULL DEFAULT '', shown_name TEXT NOT NULL DEFAULT '',
    shown_by TEXT NOT NULL DEFAULT '', greeting TEXT NOT NULL DEFAULT '', CHECK(guest<>host)
);
CREATE INDEX IF NOT EXISTS visits_by_guest ON desktop_visits(guest,phase);
CREATE INDEX IF NOT EXISTS visits_by_host ON desktop_visits(host,phase);

CREATE INDEX IF NOT EXISTS last_danger_episode ON events(actor_id,id DESC) WHERE kind IN('join','vital_recovered');
