package world

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed riverstory.sql
var riverstorySchema string

var riverstoryForms = map[string]string{
	"story_recall": "story", "rumor_start": "rumor", "rumor_tell": "rumor",
	"song_start": "song", "song_sing": "song", "radio_ask": "interview",
	"radio_answer": "interview", "radio_publish": "radio",
}

func storyEventRef(id int64) string {
	return "event-" + strconv.FormatInt(id, 10)
}

func storyEventNumber(ref string) (int64, error) {
	s, ok := strings.CutPrefix(ref, "event-")
	id, err := strconv.ParseInt(s, 10, 64)
	if !ok || err != nil || id < 1 || storyEventRef(id) != ref {
		return 0, invalid("请选择感知中的事件编号。")
	}
	return id, nil
}

// A final @event-N line cites an earlier experience or a second interview.
func storyContext(text string) (string, string) {
	text = strings.TrimSpace(text)
	i := strings.LastIndex(text, "\n@event-")
	if i < 0 {
		return text, ""
	}
	return strings.TrimSpace(text[:i]), text[i+2:]
}

// Only externally visible acts can anchor a memory. For a stone game, the
// settling turn is observable; a covered move cannot be cited even after the
// match is over. Secrets, private lessons and unpublished letters stay out.
const storyWitnessEvent = `(e.kind IN (
	'join','move','take','drop','give','give_item','say','gather','hunt','drink','eat','rest','craft',
	'build','deposit','withdraw','found_tribe','join_tribe','leave_tribe','propose_rule','endorse_rule','withdraw_rule',
	'work_make','work_reproduce','work_test','work_bind','work_widen','work_unload','work_dismantle',
	'game_publish','game_variant','game_share','game_accept','trip_arrive','shop_accept','shop_stock','shop_shift',
	'shop_serve','shop_repay','bottle_pick','bottle_release'
) OR (e.kind IN ('game_move','game_leave') AND EXISTS (
	SELECT 1 FROM river_matches m WHERE m.id=e.target AND m.phase='finished' AND m.place=e.location_id
	AND e.id=(SELECT MAX(last.id) FROM events last WHERE last.target=m.id AND last.kind IN ('game_move','game_leave'))
)))`

const storyWasThere = `(SELECT path.location_id FROM events path WHERE path.actor_id=?
	AND path.kind IN ('join','move') AND path.id<=e.id ORDER BY path.id DESC LIMIT 1)=e.location_id`

func storyWitnessed(ctx context.Context, tx *sql.Tx, resident, ref string) (int64, error) {
	id, err := storyEventNumber(ref)
	if err != nil {
		return 0, err
	}
	var found bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM events e WHERE e.id=? AND "+storyWitnessEvent+" AND "+storyWasThere+")", id, resident).Scan(&found)
	if err == nil && !found {
		return 0, conflict("需要在事情发生时亲身在场，才能把它作为见闻。")
	}
	return id, err
}

func storyVersionKnown(ctx context.Context, tx *sql.Tx, resident, ref, form string) error {
	id, err := storyEventNumber(ref)
	if err != nil {
		return err
	}
	var known bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM river_stories s JOIN events e ON e.id=s.event_id
		WHERE s.event_id=? AND s.form=? AND (e.actor_id=? OR EXISTS
		(SELECT 1 FROM heard h WHERE h.event_id=e.id AND h.resident_id=?)))`, id, form, resident, resident).Scan(&known)
	if err == nil && !known {
		return conflict("只能传下自己创作或当时亲耳听到的这个版本。")
	}
	return err
}

func storyMessage(text string, limit int) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > limit || strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n'
	}) {
		return "", invalid(fmt.Sprintf("请写 1 至 %d 字的内容。", limit))
	}
	return text, nil
}

func riverstoryAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	limit := 280
	text := a.Text
	switch a.Type {
	case "story_recall", "rumor_start":
		source, err := storyWitnessed(ctx, tx, r.ID, a.Target)
		if err != nil {
			return err
		}
		if a.Type == "story_recall" {
			var earlier string
			text, earlier = storyContext(text)
			if earlier != "" {
				id, err := storyWitnessed(ctx, tx, r.ID, earlier)
				if err != nil {
					return err
				}
				if id >= source {
					return invalid("作为缘由的记录应发生在这件事之前。")
				}
			}
			var exists bool
			err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM river_stories s JOIN events e ON s.event_id=e.id
				WHERE s.source_id=? AND s.form='story' AND e.actor_id=?)`, source, r.ID).Scan(&exists)
			if err != nil {
				return err
			}
			if exists {
				return conflict("已经为这件事留下过一个版本。")
			}
		}
	case "rumor_tell", "song_sing":
		if err := storyVersionKnown(ctx, tx, r.ID, a.Target, riverstoryForms[a.Type]); err != nil {
			return err
		}
	case "song_start":
		if a.Target != "" {
			return invalid("起一首新歌时无需来源。")
		}
	case "radio_ask":
		limit = 96
		var nearby bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM living_residents WHERE id=? AND id<>? AND location_id=?)",
			a.Target, r.ID, r.LocationID).Scan(&nearby)
		if err != nil {
			return err
		}
		if !nearby {
			return conflict("采访需要另一位居民在场。")
		}
	case "radio_answer":
		limit = 200
		id, err := storyEventNumber(a.Target)
		if err != nil {
			return err
		}
		var open bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events q JOIN living_residents host ON host.id=q.actor_id
			JOIN survival_events receipt ON receipt.event_id=q.id WHERE q.id=? AND q.kind='radio_ask'
			AND q.target=? AND q.location_id=? AND host.location_id=q.location_id AND receipt.day=?
			AND NOT EXISTS(SELECT 1 FROM river_stories s WHERE s.source_id=q.id AND s.form='interview'))`,
			id, r.ID, r.LocationID, e.Day).Scan(&open)
		if err != nil {
			return err
		}
		if !open {
			return conflict("请在采访当天与记者当面回答向你提出的待答问题。")
		}
	case "radio_publish":
		return riverstoryBroadcast(ctx, tx, r, a, e)
	default:
		return invalid("未知的河岸叙事行动。")
	}
	var err error
	e.Text, err = storyMessage(text, limit)
	return err
}

// Use the authoritative receipt day. A save opened at the standard day length
// may have had its old accelerated calendar re-dated.
const radioAired = `SELECT 1 FROM river_stories edition JOIN survival_events receipt
    ON receipt.event_id=edition.event_id WHERE edition.form='radio' AND receipt.day=?`

func riverstoryRecording(ctx context.Context, tx *sql.Tx, reporter string, day int64, ref string) (string, error) {
	id, err := storyEventNumber(ref)
	if err != nil {
		return "", err
	}
	var question, answer, guest, place string
	err = tx.QueryRowContext(ctx, `SELECT q.text,a.text,g.name,l.name FROM river_stories s
        JOIN events a ON a.id=s.event_id JOIN events q ON q.id=s.source_id
        JOIN survival_events ad ON ad.event_id=a.id JOIN residents g ON g.id=a.actor_id
        JOIN locations l ON l.id=q.location_id
        WHERE a.id=? AND a.kind='radio_answer' AND q.kind='radio_ask' AND q.actor_id=? AND ad.day=?`,
		id, reporter, day).Scan(&question, &answer, &guest, &place)
	if errors.Is(err, sql.ErrNoRows) {
		return "", conflict("播报需要自己当天采访取得的真实答复。")
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("在%s，我问%s：“%s”\n%s说：“%s”", place, guest, question, guest, answer), nil
}

func riverstoryBroadcast(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	var aired bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS("+radioAired+")", e.Day).Scan(&aired); err != nil {
		return err
	}
	if aired {
		return conflict("蓝星电台今天的节目已经播出。")
	}
	intro, other := storyContext(a.Text)
	intro, err := storyMessage(intro, 400)
	if err != nil {
		return err
	}
	clip, err := riverstoryRecording(ctx, tx, r.ID, e.Day, a.Target)
	if err != nil {
		return err
	}
	script := []string{fmt.Sprintf("蓝星第%d天，%s为你播报。", e.Day, r.Name), intro, clip}
	if other != "" {
		if other == a.Target {
			return invalid("请选另一段采访作为第二段录音。")
		}
		clip, err = riverstoryRecording(ctx, tx, r.ID, e.Day, other)
		if err != nil {
			return err
		}
		script = append(script, clip)
	}
	e.Text = strings.Join(script, "\n")
	if utf8.RuneCountInString(e.Text) > 630 {
		return invalid("这一期含现场问答的播音稿限 630 字，请缩短导语或选一段采访。")
	}
	return nil
}

// Link immutable events only after insertEvent has assigned their true ID.
// Speaker receipts share the same transaction as the publication.
func riverstoryAfter(ctx context.Context, tx *sql.Tx, r Resident, a Action, e Event) error {
	form, ok := riverstoryForms[a.Type]
	if !ok {
		return nil
	}
	var source, related any
	if a.Type != "radio_ask" && a.Type != "song_start" {
		id, err := storyEventNumber(a.Target)
		if err != nil {
			return err
		}
		source = id
	}
	if a.Type == "story_recall" || a.Type == "radio_publish" {
		if _, ref := storyContext(a.Text); ref != "" {
			id, err := storyEventNumber(ref)
			if err != nil {
				return err
			}
			related = id
		}
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO river_stories(event_id,form,source_id,related_id) VALUES(?,?,?,?)", e.ID, form, source, related)
	if err != nil {
		return err
	}
	switch form {
	case "rumor", "song", "interview":
		_, err = tx.ExecContext(ctx, `INSERT INTO heard(resident_id,event_id)
			SELECT id,? FROM living_residents WHERE location_id=? AND id<>?`, e.ID, r.LocationID, r.ID)
	}
	return err
}
