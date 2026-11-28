package world

import (
	"database/sql"
	"fmt"
)

// Run before re-dating receipts. Several completed old days may collapse into
// new day one; an elapsed shift must remain reportable with its own evidence.
func carryLifeDeadlines(tx *sql.Tx, oldToday, newToday, oldRate, newRate int64) error {
	if _, err := tx.Exec(`UPDATE river_swaps SET end_cursor=COALESCE((
		SELECT MAX(d.event_id) FROM survival_events d WHERE d.day=p.start_day), start_cursor)
		FROM river_pairs p WHERE p.id=river_swaps.pair_id AND report_day>0 AND report_day<=?`, oldToday); err != nil {
		return err
	}
	// A sealed letter promises a number of Blue Star days. A still-future
	// appointment retains the exact number of days remaining at this restart.
	const deadline = "CASE WHEN %s>?1 THEN ?2+(%s-?1) ELSE 1+(%s-1)*?3/?4 END"
	for _, due := range []struct{ table, column string }{
		{"future_letters", "opens"}, {"river_swaps", "report_day"},
	} {
		date := fmt.Sprintf(deadline, due.column, due.column, due.column)
		query := fmt.Sprintf("UPDATE %s SET %s=%s WHERE %s>0", due.table, due.column, date, due.column)
		if _, err := tx.Exec(query, oldToday, newToday, oldRate, newRate); err != nil {
			return err
		}
	}
	// Waiting is a promise for today only. Clear an expired marker even when
	// the original date and today's date would now share a calendar page.
	_, err := tx.Exec(`UPDATE river_trips SET
		waiting=CASE WHEN wait_day=?1 THEN waiting END,
		meeting_place=CASE WHEN wait_day=?1 THEN meeting_place END,
		wait_day=CASE WHEN wait_day=?1 THEN ?2 ELSE 0 END WHERE wait_day>0`, oldToday, newToday)
	return err
}

// The calendar dates printed on a piece, edition, invitation, etc. describe an
// event that already happened. When old/new day boundaries do not align,
// recover the exact date of the action that last wrote the field. Experiments
// record only a day at enrollment; started lanes retain their own timebase.
func redateLifeEntries(tx *sql.Tx, oldRate, newRate int64) error {
	for _, field := range []struct{ table, column, kinds string }{
		{"work_pieces", "day", "'work_make','work_reproduce','work_widen','work_bind','work_test','work_unload'"},
		{"work_lessons", "day", "'work_ask','work_hint','work_teach','work_close'"},
		{"river_games", "day", "'game_publish','game_variant'"},
		{"river_matches", "day", "'game_invite','game_accept','game_move','game_leave','game_decline'"},
		{"river_pairs", "created_day", "'shop_invite','trip_invite','swapday_invite'"},
		{"river_pairs", "start_day", "'shop_accept','trip_accept','swapday_accept'"},
		{"river_orders", "day", "'shop_order'"},
		{"surprise_gifts", "day", "'gift_prepare'"},
		{"bank_riddles", "day", "'riddle_hide'"},
		{"riddle_replies", "day", "'riddle_reply'"},
		{"future_letters", "day", "'letter_seal'"},
		{"timelines", "created_day", ""},
	} {
		date := "1+(a." + field.column + "-1)*?1/?2"
		prefix := ""
		if newRate%oldRate != 0 && field.kinds != "" {
			group, match := "target", "stamp.target=a.id"
			if field.table == "riddle_replies" {
				// Replies target the riddle; each seeker can write one reply.
				group, match = "target,actor_id", "stamp.target=a.riddle AND stamp.actor_id=a.seeker"
			}
			prefix = fmt.Sprintf("WITH stamp AS MATERIALIZED (SELECT %s,max(id) AS receipt FROM events WHERE kind IN (%s) GROUP BY %s) ",
				group, field.kinds, group)
			date = "COALESCE((SELECT d.day FROM stamp JOIN survival_events d ON d.event_id=stamp.receipt WHERE " + match + "), " + date + ")"
		}
		query := fmt.Sprintf("%sUPDATE %s AS a SET %s=%s WHERE a.%s>0", prefix, field.table, field.column, date, field.column)
		if _, err := tx.Exec(query, oldRate, newRate); err != nil {
			return fmt.Errorf("updating %s.%s: %w", field.table, field.column, err)
		}
	}
	return nil
}
