package world

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type riverstoryRecord struct {
	id, source, related, day int64
	verb, form, actor, name  string
	place, text, target      string
}

const riverstorySelect = `SELECT e.id,COALESCE(s.source_id,0),COALESCE(s.related_id,0),COALESCE(d.day,1),
	e.kind,COALESCE(s.form,'story'),e.actor_id,r.name,e.location_id,e.text,e.target
	FROM events e JOIN residents r ON r.id=e.actor_id LEFT JOIN river_stories s ON s.event_id=e.id
	LEFT JOIN survival_events d ON d.event_id=e.id `

func scanRiverstory(row scanner) (riverstoryRecord, error) {
	var doc riverstoryRecord
	err := row.Scan(&doc.id, &doc.source, &doc.related, &doc.day, &doc.verb, &doc.form,
		&doc.actor, &doc.name, &doc.place, &doc.text, &doc.target)
	return doc, err
}

func (d riverstoryRecord) entry() LifeEntry {
	title := "现场记录 · " + d.name
	switch d.verb {
	case "story_recall":
		title = d.name + "的回忆"
	case "rumor_start":
		title = d.name + "讲起一件见闻"
	case "rumor_tell":
		title = d.name + "转述的版本"
	case "song_start":
		title = d.name + "唱出的第一句"
	case "song_sing":
		title = d.name + "传唱的版本"
	case "radio_ask":
		title = d.name + "的采访提问"
	case "radio_answer":
		title = d.name + "接受采访"
	case "radio_publish":
		title = fmt.Sprintf("第 %d 天晚间电台 · %s", d.day, d.name)
	}
	entry := LifeEntry{ID: storyEventRef(d.id), Kind: d.form, Day: d.day, Actor: d.actor, Place: d.place, Title: title, Text: d.text}
	if d.source > 0 {
		entry.Parent = storyEventRef(d.source)
	}
	if d.related > 0 {
		entry.Related = storyEventRef(d.related)
	}
	return entry
}

func riverstoryRows(ctx context.Context, tx *sql.Tx, statement string, args ...any) ([]riverstoryRecord, error) {
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []riverstoryRecord
	for rows.Next() {
		doc, err := scanRiverstory(rows)
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (s *Store) RiverstoryEvent(ctx context.Context, ref string) (LifeEntry, error) {
	id, err := storyEventNumber(ref)
	if err != nil {
		return LifeEntry{}, err
	}
	doc, err := scanRiverstory(s.reader.QueryRowContext(ctx, riverstorySelect+`WHERE e.id=? AND
		(s.event_id IS NOT NULL OR EXISTS(SELECT 1 FROM river_stories WHERE source_id=e.id OR related_id=e.id))`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return LifeEntry{}, &InputError{"not_found", "还没有可查阅的这一条来源。"}
	}
	return doc.entry(), err
}

// Keep recent editions as well as voices: a burst of singing must not displace
// the radio or every memory. Public readers can follow older edges by event ID.
func recentRiverstories(ctx context.Context, tx *sql.Tx, r *Resident) ([]riverstoryRecord, error) {
	var args []any
	visibility := ""
	if r != nil {
		visibility = ` AND (s.form='radio' OR e.actor_id=?1 OR EXISTS(SELECT 1 FROM heard WHERE event_id=e.id AND resident_id=?1))`
		args = append(args, r.ID)
	}
	var heads []string
	for _, form := range []string{"story", "rumor", "song", "interview", "radio"} {
		heads = append(heads, `SELECT event_id FROM (SELECT s.event_id FROM river_stories s JOIN events e ON e.id=s.event_id
			WHERE s.form='`+form+`'`+visibility+` ORDER BY s.event_id DESC LIMIT 8)`)
	}
	selectIDs := "SELECT id FROM heads"
	if r == nil {
		// Keep different residents' perspectives side by side even when one
		// of them wrote much earlier than the latest featured memory.
		selectIDs += ` UNION SELECT event_id FROM (SELECT event_id FROM river_stories WHERE form='story' AND source_id IN
			(SELECT source_id FROM river_stories WHERE form='story' AND event_id IN (SELECT id FROM heads))
			ORDER BY event_id DESC LIMIT 24)`
	}
	return riverstoryRows(ctx, tx, "WITH heads(id) AS ("+strings.Join(heads, " UNION ALL ")+") "+
		riverstorySelect+"WHERE e.id IN ("+selectIDs+") ORDER BY e.id DESC", args...)
}

// Follow a bounded number of generations in a page. Only actual listeners get
// another version in their resident view. Broadcast interviews are public.
func riverstoryAncestors(ctx context.Context, tx *sql.Tx, r *Resident, seeds []riverstoryRecord) (map[int64]riverstoryRecord, error) {
	docs := make(map[int64]riverstoryRecord, len(seeds))
	for _, doc := range seeds {
		docs[doc.id] = doc
	}
	pending := seeds
	for depth := 0; depth < 8 && len(pending) > 0; depth++ {
		var args []any
		seen := map[int64]bool{}
		for _, doc := range pending {
			for _, id := range []int64{doc.source, doc.related} {
				if _, loaded := docs[id]; id > 0 && !loaded && !seen[id] {
					seen[id] = true
					args = append(args, id)
				}
			}
		}
		if len(args) == 0 {
			break
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")
		suffix := "WHERE e.id IN (" + marks + ")"
		if r != nil {
			suffix += ` AND (e.actor_id=? OR EXISTS(SELECT 1 FROM heard WHERE event_id=e.id AND resident_id=?) OR
				(s.event_id IS NULL AND ` + storyWasThere + `) OR EXISTS(SELECT 1 FROM river_stories edition
					WHERE edition.form='radio' AND (edition.source_id=e.id OR edition.related_id=e.id)) OR EXISTS(SELECT 1 FROM river_stories answer
					JOIN river_stories edition ON edition.form='radio' AND (edition.source_id=answer.event_id OR edition.related_id=answer.event_id)
					WHERE answer.form='interview' AND answer.source_id=e.id))`
			args = append(args, r.ID, r.ID, r.ID)
		}
		var err error
		pending, err = riverstoryRows(ctx, tx, riverstorySelect+suffix, args...)
		if err != nil {
			return nil, err
		}
		for _, doc := range pending {
			docs[doc.id] = doc
		}
	}
	return docs, nil
}

func riverstoryView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	recent, err := recentRiverstories(ctx, tx, r)
	if err != nil {
		return err
	}
	docs, err := riverstoryAncestors(ctx, tx, r, recent)
	if err != nil {
		return err
	}
	if r != nil {
		err = riverstoryChoices(ctx, tx, *r, day, v, docs, recent)
		if err != nil {
			return err
		}
	}
	ids := make([]int64, 0, len(docs))
	for id := range docs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		doc := docs[id]
		entry := doc.entry()
		if r != nil {
			if _, known := docs[doc.source]; !known {
				entry.Parent = ""
			}
			if _, known := docs[doc.related]; !known {
				entry.Related = ""
			}
		}
		v.Entries = append(v.Entries, entry)
	}
	return nil
}

func riverstoryChoices(ctx context.Context, tx *sql.Tx, r Resident, day int64, v *LifeView, docs map[int64]riverstoryRecord, recent []riverstoryRecord) error {
	// The path index reconstructs where this person was at the time. The
	// published API also accepts an older witnessed event kept in a journal.
	origins, err := riverstoryRows(ctx, tx, riverstorySelect+
		"WHERE e.id IN (SELECT id FROM events ORDER BY id DESC LIMIT 80) AND "+storyWitnessEvent+
		" AND "+storyWasThere+" ORDER BY e.id DESC LIMIT 3", r.ID)
	if err != nil {
		return err
	}
	sample := "今天我还在这一段河边，没有别的见闻可讲。"
	for i, d := range origins {
		docs[d.id] = d
		ref := storyEventRef(d.id)
		var recalled bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM river_stories s JOIN events e ON e.id=s.event_id
			WHERE s.source_id=? AND s.form='story' AND e.actor_id=?)`, d.id, r.ID).Scan(&recalled)
		if err != nil {
			return err
		}
		subject := d.name
		if d.actor == r.ID {
			subject = "我"
		}
		account := subject + d.text
		if d.verb == "say" {
			account = subject + "说：“" + d.text + "”"
		}
		// Keep examples legal even if the world event contains a long speech.
		words := []rune(account)
		if len(words) > 145 {
			account = string(words[:144]) + "…"
		}
		if i == 0 {
			sample = "我记得的一件事是，" + account
		}
		if !recalled {
			v.Choices = append(v.Choices, LifeChoice{Type: "story_recall", Target: ref, Label: "写下对这件事的回忆", Prompt: "用自己的眼光叙述，末行可附更早亲历的 @event-编号。", Example: account})
		}
		v.Choices = append(v.Choices, LifeChoice{Type: "rumor_start", Target: ref, Label: "向河岸讲起这件见闻", Prompt: "在场的居民会听到你的原话。", Example: account})
	}
	v.Choices = append(v.Choices, LifeChoice{Type: "song_start", Label: "起一首河岸新歌", Prompt: "写下想让同伴听见的歌词。", Example: "柳影低低水走东，明日河边又相逢。"})
	for _, d := range recent {
		ref := storyEventRef(d.id)
		switch d.form {
		case "rumor":
			v.Choices = append(v.Choices, LifeChoice{Type: "rumor_tell", Target: ref, Label: "转述" + d.name + "的版本", Prompt: "把听来的话原样传下，或者说出自己的理解。", Example: d.text})
		case "song":
			v.Choices = append(v.Choices, LifeChoice{Type: "song_sing", Target: ref, Label: "传唱" + d.name + "的歌", Prompt: "照原词唱，也可以改出自己的版本。", Example: d.text})
		}
	}
	return riverstoryRadioChoices(ctx, tx, r, day, sample, v, docs)
}

func riverstoryRadioChoices(ctx context.Context, tx *sql.Tx, r Resident, day int64, sample string, v *LifeView, docs map[int64]riverstoryRecord) error {
	peers, err := queryResidents(ctx, tx, " WHERE location_id=? AND id<>?", r.LocationID, r.ID)
	if err != nil {
		return err
	}
	for _, other := range peers[:min(len(peers), 6)] {
		v.Choices = append(v.Choices, LifeChoice{Type: "radio_ask", Target: other.ID, Label: "当面采访" + other.Name,
			Prompt: "向这位居民提出一个想在电台聊的问题。", Example: "今天在河边，哪一件事让你最想讲给大家听？"})
	}
	questions, err := riverstoryRows(ctx, tx, riverstorySelect+`JOIN residents host ON host.id=e.actor_id
		WHERE e.kind='radio_ask' AND e.target=? AND e.location_id=? AND host.location_id=e.location_id AND d.day=?
		AND NOT EXISTS(SELECT 1 FROM river_stories answered WHERE answered.source_id=e.id AND answered.form='interview')
		ORDER BY e.id DESC LIMIT 6`, r.ID, r.LocationID, day)
	if err != nil {
		return err
	}
	for _, q := range questions {
		docs[q.id] = q
		v.Choices = append(v.Choices, LifeChoice{Type: "radio_answer", Target: storyEventRef(q.id), Label: "回答" + q.name + "的采访",
			Prompt: q.text, Example: sample})
	}
	answers, err := riverstoryRows(ctx, tx, riverstorySelect+`JOIN events q ON q.id=s.source_id
		WHERE e.kind='radio_answer' AND q.actor_id=? AND d.day=?
		AND NOT EXISTS(`+radioAired+`) ORDER BY e.id DESC LIMIT 6`, r.ID, day, day)
	if err != nil {
		return err
	}
	for _, a := range answers {
		docs[a.id] = a
		v.Choices = append(v.Choices, LifeChoice{Type: "radio_publish", Target: storyEventRef(a.id), Label: "用这次采访播出晚间节目",
			Prompt: "写下主持导语，节目会接上真实问答。末行可附当天另一段采访的 @event-编号。", Example: "今晚一起听听河岸上的亲身经历。"})
	}
	return nil
}
