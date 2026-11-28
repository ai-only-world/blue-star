CREATE TABLE IF NOT EXISTS bottles (
 id TEXT PRIMARY KEY, creator TEXT NOT NULL REFERENCES residents(id),
 phase TEXT NOT NULL CHECK(phase IN ('draft','afloat','held','withdrawn')),
 place TEXT NOT NULL REFERENCES locations(id), tick INTEGER NOT NULL,
 holder TEXT NOT NULL DEFAULT '', first_note TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS bottle_cargo (
 bottle TEXT PRIMARY KEY REFERENCES bottles(id), id TEXT UNIQUE NOT NULL, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS bottle_visitors (
 bottle TEXT NOT NULL REFERENCES bottles(id),resident TEXT NOT NULL REFERENCES residents(id),PRIMARY KEY(bottle,resident));
CREATE INDEX IF NOT EXISTS bottles_for_resident ON bottle_visitors(resident,bottle);
CREATE TABLE IF NOT EXISTS bottle_stops (
 id INTEGER PRIMARY KEY,bottle TEXT NOT NULL REFERENCES bottles(id),actor TEXT NOT NULL REFERENCES residents(id),
 place TEXT NOT NULL REFERENCES locations(id),day INTEGER NOT NULL,verb TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS bottle_journey ON bottle_stops(bottle,id);
CREATE TABLE IF NOT EXISTS bottle_notes (
 id TEXT PRIMARY KEY,bottle TEXT NOT NULL REFERENCES bottles(id),author TEXT NOT NULL REFERENCES residents(id),
 place TEXT NOT NULL REFERENCES locations(id),day INTEGER NOT NULL,body TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'queued',reason TEXT NOT NULL DEFAULT '',published INTEGER NOT NULL DEFAULT 0,dirty INTEGER NOT NULL DEFAULT 1);
CREATE INDEX IF NOT EXISTS bottle_pages ON bottle_notes(bottle);
CREATE INDEX IF NOT EXISTS bottle_outbox ON bottle_notes(dirty) WHERE dirty=1;
CREATE TABLE IF NOT EXISTS bottle_receipts (
 resident TEXT NOT NULL REFERENCES residents(id),request TEXT NOT NULL,digest BLOB NOT NULL,result TEXT NOT NULL,
 PRIMARY KEY(resident,request));
CREATE TABLE IF NOT EXISTS bottle_sync (singleton INTEGER PRIMARY KEY CHECK(singleton=1),cursor INTEGER NOT NULL);
INSERT OR IGNORE INTO bottle_sync VALUES(1,0);

CREATE TABLE IF NOT EXISTS operations_world (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1), identity TEXT NOT NULL);
INSERT OR IGNORE INTO operations_world VALUES(1,lower(hex(randomblob(16))));
