package world

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed society.sql
var societySchema string

// One unit of wood per contribution allows several residents to build together.
const shelterCost = 3

type Camp struct {
	LocationID string         `json:"location_id"`
	Progress   int            `json:"progress"`
	Required   int            `json:"required"`
	Complete   bool           `json:"complete"`
	Stock      map[string]int `json:"stock"`
}

type Agreement struct {
	ID           string   `json:"id"`
	Text         string   `json:"text"`
	AuthorID     string   `json:"author_id"`
	CreatedDay   int64    `json:"created_day"`
	Withdrawn    bool     `json:"withdrawn"`
	Endorsements []string `json:"endorsements"`
}

type Tribe struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	LocationID string      `json:"location_id"`
	FounderID  string      `json:"founder_id"`
	Members    []string    `json:"members"`
	Agreements []Agreement `json:"agreements"`
}

type Society struct {
	Camps  []Camp  `json:"camps"`
	Tribes []Tribe `json:"tribes"`
}

func initSociety(tx *sql.Tx) error {
	_, err := tx.Exec(societySchema)
	return err
}

func validateSocial(a Action) (bool, error) {
	switch a.Type {
	case "build", "leave_tribe":
		if a.Text != "" || a.Target != "" {
			return true, invalid("此行动无需 text 或 target。")
		}
	case "deposit", "withdraw":
		if !validGood(a.Target) || a.Text != "" {
			return true, invalid("target 需为一种背包物资。")
		}
	case "found_tribe", "propose_rule":
		max := 240
		if a.Type == "found_tribe" {
			max = 32
		}
		if a.Target != "" || strings.TrimSpace(a.Text) == "" || utf8.RuneCountInString(a.Text) > max || strings.ContainsFunc(a.Text, unicode.IsControl) {
			return true, invalid(fmt.Sprintf("text 需为 1 至 %d 个可显示字符。", max))
		}
	case "join_tribe", "endorse_rule", "withdraw_rule":
		if !identifierPattern.MatchString(a.Target) || a.Text != "" {
			return true, invalid("target 需为可见的部落或约定 ID。")
		}
	default:
		return false, nil
	}
	return true, nil
}

func hasShelter(ctx context.Context, tx *sql.Tx, locationID string) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM camps WHERE location_id=? AND progress>=?)", locationID, shelterCost).Scan(&ok)
	return ok, err
}

func applySocial(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event, tick int64) (bool, error) {
	switch a.Type {
	case "build":
		return true, contributeToCamp(ctx, tx, r, e)
	case "deposit", "withdraw":
		return true, moveCampStock(ctx, tx, r, a, e)
	case "found_tribe", "join_tribe", "leave_tribe":
		return true, changeMembership(ctx, tx, r, a, e)
	case "propose_rule", "endorse_rule", "withdraw_rule":
		return true, recordConvention(ctx, tx, r, a, e, tick/24+1)
	default:
		return false, nil
	}
}

func contributeToCamp(ctx context.Context, tx *sql.Tx, r Resident, e *Event) error {
	var progress int
	err := tx.QueryRowContext(ctx, `INSERT INTO camps(location_id,progress) VALUES(?,1)
		ON CONFLICT(location_id) DO UPDATE SET progress=progress+1 WHERE progress<?
		RETURNING progress`, r.LocationID, shelterCost).Scan(&progress)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("这里的营地已经搭好。")
	}
	if err != nil {
		return err
	}
	// Construction and inventory debit share the caller's write transaction.
	if err = changeGoods(ctx, tx, r.ID, "wood", -1); err != nil {
		return err
	}
	e.Target = r.LocationID
	e.Text = fmt.Sprintf("拿出 1 份木材搭建营地（%d/%d）。", progress, shelterCost)
	if progress == shelterCost {
		e.Text += "营地已建成，可以休息或存放物资。"
	}
	return nil
}

func moveCampStock(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	ok, err := hasShelter(ctx, tx, r.LocationID)
	if err != nil {
		return err
	}
	if !ok {
		return conflict("这里需要先建成营地。")
	}
	if a.Type == "deposit" {
		if err = changeGoods(ctx, tx, r.ID, a.Target, -1); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO camp_stock(location_id,good,quantity) VALUES(?,?,1)
			ON CONFLICT(location_id,good) DO UPDATE SET quantity=quantity+1`, r.LocationID, a.Target)
		e.Text = "向营地存入 1 份" + goodName(a.Target) + "。"
		return err
	}
	var remaining int
	err = tx.QueryRowContext(ctx, `UPDATE camp_stock SET quantity=quantity-1
		WHERE location_id=? AND good=? AND quantity>0 RETURNING quantity`, r.LocationID, a.Target).Scan(&remaining)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("营地没有这种物资可取。")
	}
	if err != nil {
		return err
	}
	e.Text = fmt.Sprintf("从营地取出 1 份%s，营地还剩 %d 份。", goodName(a.Target), remaining)
	return changeGoods(ctx, tx, r.ID, a.Target, 1)
}

func membership(ctx context.Context, tx *sql.Tx, id string) (string, string, error) {
	var tribeID, name string
	err := tx.QueryRowContext(ctx, `SELECT t.id,t.name FROM tribe_members m JOIN tribes t ON t.id=m.tribe_id WHERE m.resident_id=?`, id).Scan(&tribeID, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return tribeID, name, err
}

func changeMembership(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	id, name, err := membership(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	if a.Type == "leave_tribe" {
		if id == "" {
			return conflict("目前没有加入部落。")
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM tribe_members WHERE resident_id=?", r.ID)
		e.Target = id
		e.Text = "离开了「" + name + "」部落。"
		return err
	}
	if id != "" {
		return conflict("你已经是「" + name + "」的成员。")
	}
	if a.Type == "found_tribe" {
		ok, err := hasShelter(ctx, tx, r.LocationID)
		if err != nil {
			return err
		}
		if !ok {
			return conflict("需要在建成的营地建立部落。")
		}
		name = strings.TrimSpace(a.Text)
		err = tx.QueryRowContext(ctx, `INSERT INTO tribes(id,name,location_id,founder_id) VALUES('t-'||lower(hex(randomblob(8))),?,?,?) RETURNING id`, name, r.LocationID, r.ID).Scan(&id)
		if err != nil {
			return err
		}
		e.Target = id
		e.Text = "建立了「" + name + "」部落。"
	} else {
		id = a.Target
		err = tx.QueryRowContext(ctx, "SELECT name FROM tribes WHERE id=? AND location_id=?", id, r.LocationID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return conflict("需要到这个部落的营地加入。")
		}
		if err != nil {
			return err
		}
		e.Text = "加入了「" + name + "」部落。"
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO tribe_members(resident_id,tribe_id) VALUES(?,?)", r.ID, id)
	return err
}

func recordConvention(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event, day int64) error {
	tribe, name, err := membership(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	if tribe == "" {
		return conflict("加入部落后才能参与它的约定。")
	}
	if a.Type == "propose_rule" {
		text := strings.TrimSpace(a.Text)
		err = tx.QueryRowContext(ctx, `INSERT INTO agreements(id,tribe_id,text,author_id,created_day) VALUES('a-'||lower(hex(randomblob(8))),?,?,?,?) RETURNING id`, tribe, text, r.ID, day).Scan(&e.Target)
		e.Text = "在「" + name + "」提出约定：" + text
		return err
	}
	var author, text string
	var withdrawn bool
	err = tx.QueryRowContext(ctx, "SELECT author_id,text,withdrawn FROM agreements WHERE tribe_id=? AND id=?", tribe, a.Target).Scan(&author, &text, &withdrawn)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("本部落没有这条约定。")
	}
	if err != nil {
		return err
	}
	if withdrawn {
		return conflict("这条约定已经撤回。")
	}
	if a.Type == "withdraw_rule" && r.ID == author {
		_, err = tx.ExecContext(ctx, "UPDATE agreements SET withdrawn=1 WHERE id=?", a.Target)
		e.Text = "撤回自己提出的约定：" + text
		return err
	}
	var result sql.Result
	if a.Type == "endorse_rule" {
		result, err = tx.ExecContext(ctx, `INSERT INTO endorsements(agreement_id,resident_id) VALUES(?,?) ON CONFLICT DO NOTHING`, a.Target, r.ID)
		e.Text = "表示赞同约定：" + text
	} else {
		result, err = tx.ExecContext(ctx, "DELETE FROM endorsements WHERE agreement_id=? AND resident_id=?", a.Target, r.ID)
		e.Text = "撤回对约定的赞同：" + text
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return conflict("这次操作没有改变你的赞同记录。")
	}
	return err
}
