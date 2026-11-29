package world

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
)

type workLesson struct {
	id, piece, teacher, learner, state, hint, place string
	name, method, teacherName, learnerName          string
	wood, fiber                                     int
	day                                             int64
	canMeet, tested                                 bool
}

const workLessonSelect = `SELECT l.id,l.piece,l.teacher,l.learner,l.state,l.hint,l.place,l.wood,l.fiber,l.day,
	p.name,p.method,t.name,s.name,(t.location_id=s.location_id AND COALESCE(i.owner_id,'')=t.id AND p.maker=t.id),
	(p.trial IS NOT NULL AND p.passed)
	FROM work_lessons l JOIN work_pieces p ON p.id=l.piece
	JOIN residents t ON t.id=l.teacher JOIN residents s ON s.id=l.learner
	LEFT JOIN items i ON i.id=l.piece`

func scanWorkLesson(row scanner) (workLesson, error) {
	var l workLesson
	err := row.Scan(&l.id, &l.piece, &l.teacher, &l.learner, &l.state, &l.hint, &l.place, &l.wood, &l.fiber,
		&l.day, &l.name, &l.method, &l.teacherName, &l.learnerName, &l.canMeet, &l.tested)
	return l, err
}

func requestWorkLesson(ctx context.Context, tx *sql.Tx, r Resident, piece string, e *Event) error {
	var teacher, name, teacherName string
	err := tx.QueryRowContext(ctx, `SELECT i.owner_id,i.name,t.name FROM items i JOIN work_pieces p ON p.id=i.id
		JOIN residents t ON t.id=i.owner_id WHERE i.id=? AND t.location_id=? AND i.owner_id<>? AND i.owner_id=p.maker`,
		piece, r.LocationID, r.ID).Scan(&teacher, &name, &teacherName)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("请向同一河段拿着作品的居民请教。")
	}
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO work_lessons(id,piece,teacher,learner,state,place,day)
		VALUES(?,?,?,?,'asked',?,?) ON CONFLICT(piece,teacher,learner) DO UPDATE SET
		state='asked',hint='',place=excluded.place,day=excluded.day WHERE work_lessons.state='closed'
		RETURNING id`, "lesson-"+rand.Text(), piece, teacher, r.ID, r.LocationID, e.Day).Scan(&e.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("这次请教已有记录。")
	}
	e.Text = "向" + teacherName + "请教「" + name + "」的做法。"
	return err
}

func workLessonAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	if a.Type != "work_hint" && a.Type != "work_reproduce" && a.Text != "" {
		return invalid("该行动只需要目标 ID。")
	}
	if a.Type == "work_ask" {
		return requestWorkLesson(ctx, tx, r, a.Target, e)
	}
	l, err := scanWorkLesson(tx.QueryRowContext(ctx, workLessonSelect+" WHERE l.id=? AND (l.teacher=? OR l.learner=?)", a.Target, r.ID, r.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("你没有参与这次请教。")
	}
	if err != nil {
		return err
	}
	if a.Type == "work_reproduce" {
		if l.learner != r.ID || l.state != "taught" {
			return conflict("须先亲眼看过老师完整示范。")
		}
		m, err := workMethodByID(l.method)
		if err != nil {
			return err
		}
		m.wood, m.fiber = l.wood, l.fiber
		if err = makeWorkPiece(ctx, tx, r, e, a.Text, m, l.piece); err != nil {
			return err
		}
		e.Text = "照着" + l.teacherName + "示范过的手法，" + e.Text
		return nil
	}
	if l.state != "asked" && l.state != "hint" {
		return conflict("这次请教已经结束。")
	}
	if a.Type == "work_close" {
		_, err = tx.ExecContext(ctx, "UPDATE work_lessons SET state='closed',place=?,day=? WHERE id=?", r.LocationID, e.Day, l.id)
		e.Text = "结束了关于「" + l.name + "」的请教。"
		return err
	}
	if r.ID != l.teacher || !l.canMeet {
		return conflict("示范时师徒须在同一河段，由持有原作的老师行动。")
	}
	switch a.Type {
	case "work_hint":
		hint, err := workWords(a.Text, 100)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE work_lessons SET state='hint',hint=?,place=?,day=? WHERE id=?", hint, r.LocationID, e.Day, l.id)
		e.Text = "告诉" + l.learnerName + "做「" + l.name + "」时的一处诀窍。"
		return err
	case "work_teach":
		if !l.tested {
			return conflict("先让原作在河面浮稳一次，再向学徒示范。")
		}
		_, err = tx.ExecContext(ctx, `UPDATE work_lessons SET state='taught',wood=p.wood,fiber=p.fiber,place=?,day=?
			FROM work_pieces p WHERE p.id=work_lessons.piece AND work_lessons.id=?`, r.LocationID, e.Day, l.id)
		e.Text = fmt.Sprintf("当面给%s完整示范了「%s」的取材与做法。", l.learnerName, l.name)
		return err
	}
	return invalid("未知的传艺行动。")
}
