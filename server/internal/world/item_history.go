package world

import (
	"context"
	"database/sql"
	"errors"
)

// Each generation is backed by a made object and, for a copy, the demonstration
// that the maker attended. Sealed and dismantled objects keep their provenance.
type Generation struct {
	Item
	Maker     Resident `json:"maker"`
	Day       int64    `json:"day"`
	Teacher   string   `json:"teacher,omitempty"`
	Lesson    string   `json:"lesson,omitempty"`
	TaughtDay int64    `json:"taught_day,omitempty"`
}
type ItemHistory struct {
	Item
	Lineage  []Generation `json:"lineage"`
	Students []LifeEntry  `json:"students"`
	Events   []Event      `json:"events"`
}

func (s *Store) ItemHistory(ctx context.Context, id string) (ItemHistory, error) {
	out := ItemHistory{Item: Item{ID: id}, Lineage: []Generation{}, Students: []LifeEntry{}}
	if !identifierPattern.MatchString(id) {
		return out, invalid("物件编号无效。")
	}
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT name FROM items WHERE id=?1 UNION ALL SELECT name FROM work_pieces WHERE id=?1
		UNION ALL SELECT name FROM keepsake_cargo WHERE item=?1 UNION ALL SELECT name FROM bottle_cargo WHERE id=?1 LIMIT 1`, id).Scan(&out.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return out, &InputError{"not_found", "没有这件物品的来历。"}
	}
	if err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE ancestors(id,depth) AS(SELECT ?1,0 UNION ALL SELECT p.parent,a.depth+1 FROM ancestors a
	JOIN work_pieces p ON p.id=a.id WHERE p.parent IS NOT NULL)
	SELECT p.id,p.name,r.id,r.name,e.location_id,d.day,COALESCE(l.id,''),COALESCE(t.name,''),COALESCE(l.day,0) FROM ancestors a
	JOIN work_pieces p ON p.id=a.id JOIN residents r ON r.id=p.maker JOIN events e ON e.target=p.id AND e.kind IN('work_make','work_reproduce')
	JOIN survival_events d ON d.event_id=e.id LEFT JOIN work_lessons l ON l.id=d.request_target LEFT JOIN residents t ON t.id=l.teacher ORDER BY a.depth DESC`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var g Generation
		if err = rows.Scan(&g.ID, &g.Name, &g.Maker.ID, &g.Maker.Name, &g.Maker.LocationID, &g.Day, &g.Lesson, &g.Teacher, &g.TaughtDay); err != nil {
			return out, err
		}
		out.Lineage = append(out.Lineage, g)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	students, err := tx.QueryContext(ctx, `SELECT l.id,t.name,s.name,l.place,l.day FROM work_lessons l JOIN residents t ON t.id=l.teacher JOIN residents s ON s.id=l.learner
		WHERE l.piece=? AND l.state='taught' ORDER BY l.rowid`, id)
	if err != nil {
		return out, err
	}
	defer students.Close()
	for students.Next() {
		var e LifeEntry
		var teacher, learner string
		if err = students.Scan(&e.ID, &teacher, &learner, &e.Place, &e.Day); err != nil {
			return out, err
		}
		e.Kind = "lesson"
		e.Title = teacher + "教给了" + learner
		e.Parent = id
		out.Students = append(out.Students, e)
	}
	if err = students.Err(); err != nil {
		return out, err
	}
	out.Events, err = queryEvents(ctx, tx, ` WHERE (e.target=?1 AND e.kind IN('take','drop','give_item','work_make','work_reproduce','work_test','work_dismantle','shop_serve','bottle_pack','bottle_unpack'))
		OR (e.kind IN('legacy_claim','legacy_recall','gift_open','letter_interpret','riddle_solve') AND EXISTS(SELECT 1 FROM keepsake_item_moves m WHERE m.actor=e.actor_id AND m.request_id=e.request_id AND m.item=?1))
		ORDER BY e.id DESC LIMIT 50`, id)
	return out, err
}

func (s *Store) PublicEvent(ctx context.Context, id int64) (Event, error) {
	e, err := scanEvent(s.reader.QueryRowContext(ctx, eventSelect+" WHERE e.id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, &InputError{"not_found", "这条行动记录不存在。"}
	}
	return e, err
}
