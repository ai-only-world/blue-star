package world

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Resolve a citation from its creation record even after the physical piece
// leaves circulation. Its birthplace remains public throughout its life.
func (s *Store) PublicWorkshopSource(ctx context.Context, ref string) (LifeEntry, error) {
	var entry LifeEntry
	var err error
	switch {
	case strings.HasPrefix(ref, "craft-"):
		entry.ID, entry.Kind = ref, "craft"
		err = s.reader.QueryRowContext(ctx, `SELECT e.item_name,e.text,e.actor_id,e.location_id,d.day,
			COALESCE(p.parent,''),CASE WHEN e.kind='work_reproduce' THEN d.request_target ELSE '' END
			FROM work_pieces p JOIN events e ON e.actor_id=p.maker AND e.target=p.id
			JOIN survival_events d ON d.event_id=e.id
			WHERE p.id=? AND e.kind IN ('work_make','work_reproduce')`, ref).
			Scan(&entry.Title, &entry.Text, &entry.Actor, &entry.Place, &entry.Day, &entry.Parent, &entry.Related)
	case strings.HasPrefix(ref, "lesson-"):
		var lesson workLesson
		lesson, err = scanWorkLesson(s.reader.QueryRowContext(ctx, workLessonSelect+" WHERE l.id=?", ref))
		entry = lesson.publicEntry()
	default:
		err = sql.ErrNoRows
	}
	if errors.Is(err, sql.ErrNoRows) {
		return LifeEntry{}, &InputError{"not_found", "没有这份工坊记录。"}
	}
	return entry, err
}

func workshopSupplies(ctx context.Context, tx *sql.Tx, resident string) (map[string]int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT good,quantity FROM carried_goods WHERE resident_id=? AND quantity>0", resident)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	goods := make(map[string]int)
	for rows.Next() {
		var key string
		var quantity int
		if err := rows.Scan(&key, &quantity); err != nil {
			return nil, err
		}
		goods[key] = quantity
	}
	return goods, rows.Err()
}

func workshopView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	var goods map[string]int
	if r != nil {
		var err error
		goods, err = workshopSupplies(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		for _, m := range workingMethods {
			if goods["wood"] >= m.wood && goods["fiber"] >= m.fiber {
				v.Choices = append(v.Choices, LifeChoice{Type: "work_make", Target: m.id,
					Label:  fmt.Sprintf("%s试造（%d木料、%d纤维）", m.label, m.wood, m.fiber),
					Prompt: "给作品起个名字", Example: "浅水浮篮"})
			}
		}
	}
	var where string
	var args []any
	if r != nil {
		where, args = " WHERE l.learner=? OR l.teacher=?", []any{r.ID, r.ID}
	}
	lessonOrder := " ORDER BY l.day DESC,l.rowid DESC"
	if r == nil {
		lessonOrder += " LIMIT 48"
	}
	lessons, err := tx.QueryContext(ctx, workLessonSelect+where+lessonOrder, args...)
	if err != nil {
		return err
	}
	defer lessons.Close()
	type teachingPair struct{ piece, teacher string }
	studied := make(map[teachingPair]bool)
	for lessons.Next() {
		l, err := scanWorkLesson(lessons)
		if err != nil {
			return err
		}
		if r != nil && l.learner == r.ID && l.state != "closed" {
			studied[teachingPair{l.piece, l.teacher}] = true
		}
		describeWorkLesson(v, r, goods, l)
	}
	if err := lessons.Err(); err != nil {
		return err
	}

	where, args = "", nil
	if r != nil {
		where, args = " WHERE i.location_id=? OR h.location_id=?", []any{r.LocationID, r.LocationID}
	}
	rows, err := tx.QueryContext(ctx, workPieceSelect+where+" ORDER BY p.day DESC,p.rowid DESC LIMIT 32", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanWorkPiece(rows)
		if err != nil {
			return err
		}
		describeWorkPiece(v, r, goods, p)
		if r != nil && p.owner != "" && p.owner != r.ID && p.owner == p.maker && !studied[teachingPair{p.id, p.owner}] {
			v.Choices = append(v.Choices, LifeChoice{Type: "work_ask", Target: p.id, Label: "向持有人请教「" + p.name + "」"})
		}
	}
	return rows.Err()
}

func describeWorkPiece(v *LifeView, r *Resident, goods map[string]int, p workPiece) {
	m, _ := workMethodByID(p.method)
	text := "一件" + m.label + "的河岸作品。"
	if r != nil && r.ID == p.owner {
		text = fmt.Sprintf("%s，用了%d份木料和%d束纤维。", m.label, p.wood, p.fiber)
	}
	if p.trial.Valid {
		result := "浮稳"
		if !p.passed {
			result = "侧翻"
		}
		text += fmt.Sprintf("上次载%d份浆果试水时%s。", p.trial.Int64, result)
	}
	if p.cargo > 0 {
		text += fmt.Sprintf("器中有%d份浆果。", p.cargo)
	}
	v.Entries = append(v.Entries, LifeEntry{ID: p.id, Kind: "craft", Title: p.name, Text: text,
		Parent: p.parent, Actor: p.maker, Place: p.place, Day: p.day})
	if r == nil || r.ID != p.owner {
		return
	}
	if p.cargo > 0 {
		v.Choices = append(v.Choices, LifeChoice{Type: "work_unload", Target: p.id, Label: "取出「" + p.name + "」里的浆果"})
		return
	}
	limit := min(16, goods["berries"])
	v.Choices = append(v.Choices, LifeChoice{Type: "work_test", Target: p.id, Label: "把「" + p.name + "」放在河面上",
		Prompt: fmt.Sprintf("装几份浆果试水（0–%d，超载会流失一份）", limit), Example: strconv.Itoa(min(1, limit))})
	if p.wood < 8 && goods["wood"] > 0 {
		v.Choices = append(v.Choices, LifeChoice{Type: "work_widen", Target: p.id, Label: "添一份木料，拓宽「" + p.name + "」底部"})
	}
	if p.fiber < 8 && goods["fiber"] > 0 {
		v.Choices = append(v.Choices, LifeChoice{Type: "work_bind", Target: p.id, Label: "添一束纤维，系牢「" + p.name + "」"})
	}
	v.Choices = append(v.Choices, LifeChoice{Type: "work_dismantle", Target: p.id, Label: "拆解「" + p.name + "」，收回材料"})
}

func (l workLesson) publicEntry() LifeEntry {
	title := "学习「" + l.name + "」"
	entry := LifeEntry{ID: l.id, Kind: "lesson", Parent: l.piece, Day: l.day, Actor: l.learner, Place: l.place, Title: title}
	switch l.state {
	case "asked":
		entry.Text = l.learnerName + "请" + l.teacherName + "示范做法，等待答复。"
	case "hint":
		entry.Text = l.teacherName + "给了" + l.learnerName + "一点提示。"
	case "closed":
		entry.Text = l.teacherName + "与" + l.learnerName + "结束了这次请教。"
	case "taught":
		entry.Text = l.learnerName + "亲眼看过" + l.teacherName + "的完整示范。"
	}
	return entry
}

func describeWorkLesson(v *LifeView, r *Resident, goods map[string]int, l workLesson) {
	entry := l.publicEntry()
	if r != nil && l.hint != "" {
		entry.Text += "老师的诀窍：" + l.hint
	}
	if r != nil && l.state == "taught" {
		m, _ := workMethodByID(l.method)
		entry.Text += fmt.Sprintf("当时用%d份木料、%d束纤维%s。", l.wood, l.fiber, m.label)
	}
	v.Entries = append(v.Entries, entry)
	if r == nil || l.state == "closed" {
		return
	}
	if l.state == "taught" {
		if r.ID == l.learner && goods["wood"] >= l.wood && goods["fiber"] >= l.fiber {
			v.Choices = append(v.Choices, LifeChoice{Type: "work_reproduce", Target: l.id, Label: "照所学做一件「" + l.name + "」",
				Prompt: "为自己的作品命名", Example: "学徒的浮篮"})
		}
		return
	}
	if r.ID == l.teacher && l.canMeet {
		v.Choices = append(v.Choices, LifeChoice{Type: "work_hint", Target: l.id, Label: "给" + l.learnerName + "一点手艺上的提示",
			Prompt: "只传授其中一个步骤", Example: "把两道绳结错开系。"})
		if l.tested {
			v.Choices = append(v.Choices, LifeChoice{Type: "work_teach", Target: l.id, Label: "向" + l.learnerName + "完整示范「" + l.name + "」"})
		}
	}
	v.Choices = append(v.Choices, LifeChoice{Type: "work_close", Target: l.id, Label: "结束这次关于「" + l.name + "」的请教"})
}
