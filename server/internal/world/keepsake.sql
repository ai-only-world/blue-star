CREATE TABLE IF NOT EXISTS surprise_gifts (
    id TEXT PRIMARY KEY,
    host TEXT NOT NULL REFERENCES residents(id),
    recipient TEXT NOT NULL REFERENCES residents(id),
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL,
    note TEXT NOT NULL,
    stage TEXT NOT NULL DEFAULT 'preparing' CHECK(stage IN ('preparing','wrapped','opened'))
);
CREATE INDEX IF NOT EXISTS gifts_by_recipient ON surprise_gifts(recipient,stage);

CREATE TABLE IF NOT EXISTS gift_helpers (
    gift TEXT NOT NULL REFERENCES surprise_gifts(id),
    resident TEXT NOT NULL REFERENCES residents(id),
    status TEXT NOT NULL DEFAULT 'invited' CHECK(status IN ('invited','joined','declined')),
    PRIMARY KEY (gift,resident)
);
CREATE INDEX IF NOT EXISTS gifts_by_helper ON gift_helpers(resident,status);

CREATE TABLE IF NOT EXISTS gift_stories (
    gift TEXT NOT NULL REFERENCES surprise_gifts(id),
    contributor TEXT NOT NULL REFERENCES residents(id),
    PRIMARY KEY (gift,contributor)
);

CREATE TABLE IF NOT EXISTS bank_riddles (
    id TEXT PRIMARY KEY,
    author TEXT NOT NULL REFERENCES residents(id),
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL,
    title TEXT NOT NULL,
    answer TEXT NOT NULL,
    stage TEXT NOT NULL DEFAULT 'draft' CHECK(stage IN ('draft','open','solved')),
    finder TEXT REFERENCES residents(id)
);
CREATE TABLE IF NOT EXISTS riddle_marks (
    riddle TEXT NOT NULL REFERENCES bank_riddles(id),
    step INTEGER NOT NULL,
    place TEXT NOT NULL REFERENCES locations(id),
    clue TEXT NOT NULL,
    PRIMARY KEY (riddle,step)
);
CREATE INDEX IF NOT EXISTS marks_at_bank ON riddle_marks(place,riddle);
CREATE TABLE IF NOT EXISTS riddle_trails (
    riddle TEXT NOT NULL REFERENCES bank_riddles(id),
    seeker TEXT NOT NULL REFERENCES residents(id),
    last_step INTEGER NOT NULL,
    PRIMARY KEY (riddle,seeker)
);
CREATE INDEX IF NOT EXISTS trails_by_seeker ON riddle_trails(seeker,riddle);
CREATE TABLE IF NOT EXISTS riddle_replies (
    id TEXT PRIMARY KEY,
    riddle TEXT NOT NULL,
    seeker TEXT NOT NULL,
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL,
    body TEXT NOT NULL,
    UNIQUE(riddle,seeker),
    FOREIGN KEY (riddle,seeker) REFERENCES riddle_trails(riddle,seeker)
);

CREATE TABLE IF NOT EXISTS future_letters (
    id TEXT PRIMARY KEY,
    author TEXT NOT NULL REFERENCES residents(id),
    place TEXT NOT NULL REFERENCES locations(id),
    day INTEGER NOT NULL,
    opens INTEGER NOT NULL,
    inscription TEXT NOT NULL,
    intention TEXT NOT NULL,
    reader TEXT REFERENCES residents(id),
    interpretation TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS letters_at_bank ON future_letters(place,opens);

-- Sealed unique items leave the ordinary inventory, as they do in a bottle.
-- Keep the gift's provenance after the original item returns to circulation.
CREATE TABLE IF NOT EXISTS keepsake_cargo (
    package TEXT NOT NULL,
    item TEXT NOT NULL,
    name TEXT NOT NULL,
    giver TEXT NOT NULL REFERENCES residents(id),
    story TEXT NOT NULL,
    claimed INTEGER NOT NULL DEFAULT 0 CHECK(claimed IN (0,1)),
    PRIMARY KEY (package,item)
);
CREATE UNIQUE INDEX IF NOT EXISTS one_sealed_keepsake ON keepsake_cargo(item) WHERE claimed=0;
-- Replay keys contain only item disposition. Secret instructions and contents
-- are never needed when reconstructing a historical scene.
CREATE TABLE IF NOT EXISTS keepsake_item_moves (
    actor TEXT NOT NULL REFERENCES residents(id),
    request_id TEXT NOT NULL,
    item TEXT NOT NULL,
    name TEXT NOT NULL,
    owner TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (actor,request_id,item)
);
CREATE INDEX IF NOT EXISTS keepsake_item_history ON keepsake_item_moves(item,actor,request_id);
