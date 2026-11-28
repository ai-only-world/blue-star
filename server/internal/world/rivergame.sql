-- Rule editions are immutable. A visiting player can carry an edition to a
-- new bank, where future arrivals can read it without its author present.
CREATE TABLE IF NOT EXISTS river_games (
    id TEXT PRIMARY KEY,
    parent TEXT REFERENCES river_games(id),
    rules TEXT NOT NULL,
    creator TEXT NOT NULL REFERENCES residents(id),
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS river_game_boards (
    place TEXT NOT NULL REFERENCES locations(id),
    game TEXT NOT NULL REFERENCES river_games(id),
    PRIMARY KEY(place,game)
);
CREATE TABLE IF NOT EXISTS river_game_players (
    resident TEXT NOT NULL REFERENCES residents(id),
    game TEXT NOT NULL REFERENCES river_games(id),
    PRIMARY KEY(resident,game)
);
CREATE TABLE IF NOT EXISTS river_matches (
    id TEXT PRIMARY KEY,
    game TEXT NOT NULL REFERENCES river_games(id),
    host TEXT NOT NULL REFERENCES residents(id),
    guest TEXT NOT NULL REFERENCES residents(id),
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL,
    phase TEXT NOT NULL CHECK(phase IN ('invited','playing','finished','declined','cancelled')),
    turn TEXT NOT NULL REFERENCES residents(id),
    stones INTEGER NOT NULL,
    host_returned INTEGER NOT NULL DEFAULT 0,
    guest_returned INTEGER NOT NULL DEFAULT 0,
    hidden INTEGER NOT NULL DEFAULT 0,
    reveals INTEGER NOT NULL DEFAULT 0,
    host_score INTEGER NOT NULL DEFAULT 0,
    guest_score INTEGER NOT NULL DEFAULT 0,
    winner TEXT REFERENCES residents(id),
    CHECK(host <> guest)
);
CREATE INDEX IF NOT EXISTS river_matches_at ON river_matches(place,day);
CREATE INDEX IF NOT EXISTS river_matches_host ON river_matches(host,day);
CREATE INDEX IF NOT EXISTS river_matches_guest ON river_matches(guest,day);
CREATE INDEX IF NOT EXISTS river_finished_edition ON river_matches(game) WHERE phase='finished';
CREATE UNIQUE INDEX IF NOT EXISTS river_open_challenge ON river_matches(game,min(host,guest),max(host,guest),place)
    WHERE phase IN ('invited','playing');
