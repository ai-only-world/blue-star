package world

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed workshop.sql
var workshopSchema string

type workMethod struct {
	id, label   string
	wood, fiber int
}

var workingMethods = []workMethod{
	{"lash", "并排捆扎", 1, 1},
	{"weave", "交叉编织", 1, 2},
	{"stack", "叠架", 2, 1},
}

func workMethodByID(id string) (workMethod, error) {
	for _, m := range workingMethods {
		if m.id == id {
			return m, nil
		}
	}
	return workMethod{}, invalid("试造可选 lash（捆扎）、weave（编织）或 stack（叠架）。")
}

type workPiece struct {
	id, name, maker, method, parent, owner, place string
	wood, fiber, cargo                            int
	trial                                         sql.NullInt64
	passed                                        bool
	day                                           int64
}

// Join to ordinary items so sealed or dismantled pieces cannot be handled.
const workPieceSelect = `SELECT p.id,p.name,p.maker,p.method,p.wood,p.fiber,p.cargo,p.trial,p.passed,
	COALESCE(p.parent,''),p.day,COALESCE(i.owner_id,''),COALESCE(i.location_id,h.location_id)
	FROM work_pieces p JOIN items i ON i.id=p.id LEFT JOIN residents h ON h.id=i.owner_id`

func scanWorkPiece(row scanner) (workPiece, error) {
	var p workPiece
	err := row.Scan(&p.id, &p.name, &p.maker, &p.method, &p.wood, &p.fiber, &p.cargo, &p.trial,
		&p.passed, &p.parent, &p.day, &p.owner, &p.place)
	return p, err
}

// Buoyancy and the strength of the seams both constrain the actual load.
func (p workPiece) capacity() int {
	switch p.method {
	case "weave":
		return min(2*p.wood-1, 3*p.fiber)
	case "stack":
		return min(3*p.wood-2, 2*p.fiber)
	default: // parallel poles tied together
		return min(2*p.wood, 2*p.fiber) - 1
	}
}

func workWords(text string, limit int) (string, error) {
	word := strings.TrimSpace(text)
	if word == "" || utf8.RuneCountInString(word) > limit || strings.ContainsFunc(text, unicode.IsControl) {
		return "", invalid(fmt.Sprintf("请填写 1 至 %d 个可显示字符。", limit))
	}
	return word, nil
}

func ownedWorkPiece(ctx context.Context, tx *sql.Tx, resident, id string) (workPiece, error) {
	p, err := scanWorkPiece(tx.QueryRowContext(ctx, workPieceSelect+" WHERE p.id=? AND i.owner_id=?", id, resident))
	if errors.Is(err, sql.ErrNoRows) {
		return p, conflict("请取回这件作品，放进自己的背包。")
	}
	return p, err
}

func makeWorkPiece(ctx context.Context, tx *sql.Tx, r Resident, e *Event, name string, m workMethod, parent string) error {
	name, err := workWords(name, 32)
	if err != nil {
		return err
	}
	if err = changeGoods(ctx, tx, r.ID, "wood", -m.wood); err != nil {
		return err
	}
	if err = changeGoods(ctx, tx, r.ID, "fiber", -m.fiber); err != nil {
		return err
	}
	id := "craft-" + rand.Text()
	_, err = tx.ExecContext(ctx, `INSERT INTO work_pieces(id,name,maker,method,wood,fiber,parent,day)
		VALUES(?,?,?,?,?,?,NULLIF(?,''),?)`, id, name, r.ID, m.id, m.wood, m.fiber, parent, e.Day)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO items(id,name,owner_id) VALUES(?,?,?)", id, name, r.ID); err != nil {
		return err
	}
	e.Target, e.ItemName = id, name
	e.Text = fmt.Sprintf("用%d份木料、%d束纤维%s，做出了「%s」。", m.wood, m.fiber, m.label, name)
	return nil
}

func workshopAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	switch a.Type {
	case "work_make":
		m, err := workMethodByID(a.Target)
		if err != nil {
			return err
		}
		return makeWorkPiece(ctx, tx, r, e, a.Text, m, "")
	case "work_ask", "work_hint", "work_teach", "work_close", "work_reproduce":
		return workLessonAction(ctx, tx, r, a, e)
	case "work_test", "work_widen", "work_bind", "work_unload", "work_dismantle":
	default:
		return invalid("未知的工坊行动。")
	}
	if a.Type != "work_test" && a.Text != "" {
		return invalid("此行动只需要作品 ID。")
	}
	p, err := ownedWorkPiece(ctx, tx, r.ID, a.Target)
	if err != nil {
		return err
	}
	e.ItemName = p.name
	if a.Type == "work_unload" {
		if p.cargo == 0 {
			return conflict("作品里没有浆果。")
		}
		if err = changeGoods(ctx, tx, r.ID, "berries", p.cargo); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE work_pieces SET cargo=0,day=? WHERE id=?", e.Day, p.id)
		e.Text = fmt.Sprintf("从「%s」里取回了%d份浆果。", p.name, p.cargo)
		return err
	}
	if p.cargo != 0 {
		return conflict("先卸下作品里的浆果。")
	}
	switch a.Type {
	case "work_test":
		return workWaterTrial(ctx, tx, r, p, a.Text, e)
	case "work_widen", "work_bind":
		component := "wood"
		if a.Type == "work_bind" {
			component = "fiber"
		}
		if (component == "wood" && p.wood == 8) || (component == "fiber" && p.fiber == 8) {
			return conflict("这一种材料已用足八份。")
		}
		if err = changeGoods(ctx, tx, r.ID, component, -1); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE work_pieces SET wood=wood+(?='wood'),fiber=fiber+(?='fiber'),
			trial=NULL,passed=0,day=? WHERE id=?`, component, component, e.Day, p.id)
		e.Text = fmt.Sprintf("给「%s」添了一份%s，等着重新试水。", p.name, goodName(component))
		return err
	case "work_dismantle":
		if err = changeGoods(ctx, tx, r.ID, "wood", p.wood); err != nil {
			return err
		}
		if err = changeGoods(ctx, tx, r.ID, "fiber", p.fiber); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND owner_id=?", p.id, r.ID)
		e.Text = fmt.Sprintf("拆开了「%s」，收回%d份木料、%d束纤维。", p.name, p.wood, p.fiber)
		return err
	}
	return invalid("未知的工坊行动。")
}

func workWaterTrial(ctx context.Context, tx *sql.Tx, r Resident, p workPiece, text string, e *Event) error {
	load, err := strconv.Atoi(text)
	if err != nil || load < 0 || load > 16 || text != strconv.Itoa(load) {
		return invalid("请用 0 至 16 的整数表示试水装入的浆果份数。")
	}
	passed, cargo := load <= p.capacity(), load
	if load > 0 {
		if err = changeGoods(ctx, tx, r.ID, "berries", -load); err != nil {
			return err
		}
	}
	if passed {
		e.Text = fmt.Sprintf("「%s」载着%d份浆果浮稳了。", p.name, load)
		if load == 0 {
			e.Text = "把空载的「" + p.name + "」放在河面上，它稳稳地浮了起来。"
		}
	} else {
		cargo = 0
		// One portion washes away. The resident retrieves all other berries.
		if load > 1 {
			if err = changeGoods(ctx, tx, r.ID, "berries", load-1); err != nil {
				return err
			}
		}
		e.Text = fmt.Sprintf("「%s」载%d份浆果时侧翻，捞回%d份，水流带走了一份。", p.name, load, load-1)
	}
	_, err = tx.ExecContext(ctx, "UPDATE work_pieces SET cargo=?,trial=?,passed=?,day=? WHERE id=?", cargo, load, passed, e.Day, p.id)
	return err
}
