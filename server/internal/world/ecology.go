package world

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

//go:embed ecology.sql
var ecologySchema string

type Body struct {
	Vital      *VitalState `json:"vital,omitempty"`
	ResidentID string      `json:"resident_id"`
	Hunger     int         `json:"hunger"`
	Thirst     int         `json:"thirst"`
	Energy     int         `json:"energy"`
}

type Pack struct {
	ResidentID string         `json:"resident_id"`
	Goods      map[string]int `json:"goods"`
}

type Habitat struct {
	LocationID string         `json:"location_id"`
	Water      bool           `json:"water"`
	Resources  map[string]int `json:"resources"`
}

type Ecology struct {
	Bodies []Body    `json:"bodies"`
	Packs  []Pack    `json:"packs"`
	Sites  []Habitat `json:"sites"`
}

var goodLabels = map[string]string{
	"berries": "浆果", "meat": "猎获食物", "wood": "木料", "fiber": "纤维", "basket": "编篮",
}

func validGood(good string) bool  { _, ok := goodLabels[good]; return ok }
func goodName(good string) string { return goodLabels[good] }

// Each river reach has different carrying capacity. New reaches use a fertile
// riverbank profile. Capacities and growth rates are pinned when a patch is born.
type riverYield struct{ berries, wood, fiber, prey int }

var riverBiomes = map[string]riverYield{
	"spring": {8, 14, 5, 6}, "shoal": {8, 9, 6, 5}, "bend": {12, 12, 9, 4},
	"reeds": {6, 5, 18, 7}, "mouth": {10, 5, 12, 8},
}

func initEcology(tx *sql.Tx, locations []Location, tick int64) error {
	if _, err := tx.Exec(ecologySchema); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO vitals(resident_id,hunger,thirst,energy,updated_tick)
		SELECT id,18,22,85,? FROM residents`, tick); err != nil {
		return err
	}
	for _, site := range locations {
		biome, ok := riverBiomes[site.ID]
		if !ok {
			biome = riverYield{8, 8, 8, 4}
		}
		for _, patch := range []struct {
			kind      string
			cap, rate int
		}{
			{"berries", biome.berries, 4}, {"wood", biome.wood, 6}, {"fiber", biome.fiber, 4}, {"prey", biome.prey, 8},
		} {
			_, err := tx.Exec(`INSERT OR IGNORE INTO resource_patches(location_id,kind,capacity,available,hours_per_unit,updated_tick)
				VALUES(?,?,?,?,?,?)`, site.ID, patch.kind, patch.cap, patch.cap, patch.rate, tick)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func birthEcology(ctx context.Context, tx *sql.Tx, id string, tick int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO vitals(resident_id,hunger,thirst,energy,updated_tick)
		VALUES(?,18,22,85,?)`, id, tick)
	return err
}

// Changes are projected from the last action. Looking at a resident or a patch
// cannot change its rate of decay or recovery. Time jumps saturate at bounds.
func projectedBody(b Body, from, tick int64) Body {
	hours := int(min(int64(100), max(int64(0), tick-from)))
	b.Hunger = min(100, b.Hunger+2*hours)
	b.Thirst = min(100, b.Thirst+3*hours)
	b.Energy = max(0, b.Energy-hours)
	return b
}

func patchAvailable(capacity, available int, rate, from, tick int64) int {
	regrown := max(int64(0), tick/rate-from/rate)
	return available + int(min(int64(capacity-available), regrown))
}

func changeGoods(ctx context.Context, tx *sql.Tx, id, good string, delta int) error {
	if !validGood(good) {
		return invalid("未知物资。")
	}
	if delta > 0 {
		_, err := tx.ExecContext(ctx, `INSERT INTO carried_goods(resident_id,good,quantity) VALUES(?,?,?)
			ON CONFLICT(resident_id,good) DO UPDATE SET quantity=carried_goods.quantity+excluded.quantity`, id, good, delta)
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE carried_goods SET quantity=quantity+? WHERE resident_id=? AND good=? AND quantity>=?`, delta, id, good, -delta)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return conflict("背包里的" + goodName(good) + "不足。")
	}
	return err
}

func goodsCount(ctx context.Context, tx *sql.Tx, id, good string) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT quantity FROM carried_goods WHERE resident_id=? AND good=?),0)`, id, good).Scan(&n)
	return n, err
}

func validateEcology(a Action) (bool, error) {
	var valid bool
	switch a.Type {
	case "gather":
		valid = (a.Target == "berries" || a.Target == "wood" || a.Target == "fiber") && a.Text == ""
	case "craft":
		valid = a.Target == "basket" && a.Text == ""
	case "eat":
		valid = (a.Target == "berries" || a.Target == "meat") && a.Text == ""
	case "hunt", "rest", "drink":
		valid = a.Target == "" && a.Text == ""
	case "give":
		valid = identifierPattern.MatchString(a.Target) && validGood(a.Text)
	default:
		return false, nil
	}
	if !valid {
		return true, invalid("该行动的 target 或 text 不符合规则。")
	}
	return true, nil
}

func loadBody(ctx context.Context, tx *sql.Tx, id string, tick int64) (Body, error) {
	b := Body{ResidentID: id}
	var from int64
	err := tx.QueryRowContext(ctx, `SELECT hunger,thirst,energy,updated_tick FROM vitals WHERE resident_id=?`, id).
		Scan(&b.Hunger, &b.Thirst, &b.Energy, &from)
	return projectedBody(b, from, tick), err
}

func spendEffort(b *Body, cost int) error {
	if b.Hunger >= 70 {
		cost += 3
	}
	if b.Thirst >= 70 {
		cost += 4
	}
	if b.Energy < cost {
		return conflict("体力不足，先休息；进食和饮水可减轻劳动消耗。")
	}
	b.Energy -= cost
	return nil
}

var effortCost = map[string]int{"move": 3, "gather": 5, "hunt": 15, "craft": 7, "build": 5}

func applyEcology(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event, tick int64) (bool, error) {
	cost := effortCost[a.Type]
	handled := a.Type != "move" && a.Type != "build"
	if cost == 0 {
		switch a.Type {
		case "drink", "rest", "eat", "give":
		default:
			return false, nil
		}
	}
	b, err := loadBody(ctx, tx, r.ID, tick)
	if err != nil {
		return handled, err
	}
	if (a.Type == "hunt" || a.Type == "build" || a.Type == "craft") && (b.Hunger >= 90 || b.Thirst >= 90) {
		return handled, conflict("饥饿或口渴已达 90，先补充食物或饮水，再进行重体力劳动。")
	}
	if cost > 0 {
		if err = spendEffort(&b, cost); err != nil {
			return handled, err
		}
	}
	switch a.Type {
	case "gather", "hunt":
		err = harvest(ctx, tx, r, a, e, tick)
	case "drink":
		b.Thirst = max(0, b.Thirst-55)
		e.Text = "在河岸饮水解渴。"
	case "rest":
		var sheltered bool
		sheltered, err = hasShelter(ctx, tx, r.LocationID)
		if sheltered {
			b.Energy = min(100, b.Energy+55)
			e.Text = "在营地庇护下休息，恢复了体力。"
		} else {
			b.Energy = min(100, b.Energy+30)
			e.Text = "在河岸休息，恢复了体力。"
		}
	case "eat":
		err = changeGoods(ctx, tx, r.ID, a.Target, -1)
		value := 30
		if a.Target == "meat" {
			value = 45
		}
		b.Hunger = max(0, b.Hunger-value)
		e.Text = "吃了一份" + goodName(a.Target) + "。"
	case "craft":
		if err = changeGoods(ctx, tx, r.ID, "wood", -1); err == nil {
			err = changeGoods(ctx, tx, r.ID, "fiber", -2)
		}
		if err == nil {
			err = changeGoods(ctx, tx, r.ID, "basket", 1)
		}
		e.Text = "用一份木料和两份纤维做成了一个编篮。"
	case "give":
		if r.ID == a.Target {
			return true, conflict("请把物资交给同地的另一位居民。")
		}
		var name string
		err = tx.QueryRowContext(ctx, `SELECT name FROM living_residents WHERE id=? AND location_id=?`, a.Target, r.LocationID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return true, conflict("收取物资的居民须在同一河段。")
		}
		if err == nil {
			err = changeGoods(ctx, tx, r.ID, a.Text, -1)
		}
		if err == nil {
			err = changeGoods(ctx, tx, a.Target, a.Text, 1)
		}
		e.Text = "把一份" + goodName(a.Text) + "交给了" + name + "。"
	}
	if err != nil {
		return handled, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE vitals SET hunger=?,thirst=?,energy=?,updated_tick=MAX(updated_tick,?) WHERE resident_id=?`, b.Hunger, b.Thirst, b.Energy, tick, r.ID)
	return handled, err
}

func harvest(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event, tick int64) error {
	kind := a.Target
	if a.Type == "hunt" {
		kind = "prey"
	}
	var capacity, stored, attempts int
	var rate, from int64
	if err := tx.QueryRowContext(ctx, `SELECT capacity,available,hours_per_unit,updated_tick,attempts
		FROM resource_patches WHERE location_id=? AND kind=?`, r.LocationID, kind).Scan(&capacity, &stored, &rate, &from, &attempts); err != nil {
		return err
	}
	available := patchAvailable(capacity, stored, rate, from, tick)
	if available == 0 {
		return conflict("这处资源已经耗尽，稍后会再生，也可以前往其他河段。")
	}
	used, gained, good := 1, 1, kind
	if a.Type == "hunt" {
		attempts++
		// Opportunities rotate with local disturbance; reusing a request cannot
		// reroll. In darkness another opportunity passes without a catch.
		opportunity := (attempts - 1) % 4
		hour := tick % 24
		if opportunity == 0 || (opportunity == 2 && (hour < 6 || hour >= 18)) {
			used, gained = 0, 0
			e.Text = "追寻猎物踪迹后空手而归，消耗了体力。"
		} else {
			good, gained = "meat", 2
			e.Text = "带回两份猎获食物。"
		}
	} else {
		n, err := goodsCount(ctx, tx, r.ID, "basket")
		if err != nil {
			return err
		}
		if n > 0 {
			used = min(2, available)
		}
		gained = used
		e.Text = fmt.Sprintf("采集了 %d 份%s。", gained, goodName(kind))
	}
	if gained > 0 {
		if err := changeGoods(ctx, tx, r.ID, good, gained); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE resource_patches SET available=?,updated_tick=MAX(updated_tick,?),attempts=?
		WHERE location_id=? AND kind=?`, available-used, tick, attempts, r.LocationID, kind)
	return err
}
