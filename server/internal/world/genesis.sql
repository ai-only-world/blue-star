CREATE TABLE IF NOT EXISTS locations (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    x INTEGER NOT NULL,
    y INTEGER NOT NULL,
    reach INTEGER NOT NULL UNIQUE
);
INSERT OR IGNORE INTO locations VALUES
    ('spring','林间河源','山泉从石缝中流出。溪边的林地潮湿而安静。',19,18,1),
    ('shoal','卵石浅滩','清水漫过一片卵石，岸上散落着细枝。沿岸能走向林间河源或柳湾。',41,32,2),
    ('bend','柳湾','低垂的柳枝掠过水面，河流在这里拐了一个弯。',51,51,3),
    ('reeds','芦苇岸','芦苇在风中轻响，一条狭窄的小径沿岸伸展。',72,65,4),
    ('mouth','下游湿地','几道水流汇入湿地，软泥上印着鸟的足迹。',82,84,5);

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
INSERT OR IGNORE INTO items(id,name,location_id) VALUES
    ('spring-stone','青石','spring'),
    ('shoal-branch','枯枝','shoal'),
    ('shoal-pebble','卵石','shoal'),
    ('bend-twig','柳枝','bend'),
    ('reeds-stalk','苇杆','reeds'),
    ('mouth-shell','河蚌壳','mouth');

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
