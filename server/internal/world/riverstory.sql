-- Narratives are world events. Edges connect each version to the event its
-- author experienced, the words they heard or the interview they recorded.
CREATE TABLE IF NOT EXISTS river_stories (
    event_id INTEGER PRIMARY KEY REFERENCES events(id),
    form TEXT NOT NULL,
    source_id INTEGER REFERENCES events(id),
    related_id INTEGER REFERENCES events(id)
);
CREATE INDEX IF NOT EXISTS river_stories_by_form ON river_stories(form,event_id);
CREATE INDEX IF NOT EXISTS river_stories_by_source ON river_stories(source_id,event_id);
CREATE INDEX IF NOT EXISTS river_stories_by_context ON river_stories(related_id) WHERE related_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS riverstory_match_settlement ON events(target,id DESC) WHERE kind IN ('game_move','game_leave');
