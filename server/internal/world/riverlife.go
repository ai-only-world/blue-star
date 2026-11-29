package world

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed riverlife.sql
var riverlifeSchema string

// Early river-life saves inferred when a shift ended from its printed day.
// Give those shifts an explicit deadline before calendar migration redates them.
func upgradeRiverSwaps(tx *sql.Tx) error {
	var old bool
	if err := tx.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM pragma_table_info('river_swaps') WHERE name='report_day')").Scan(&old); err != nil || !old {
		return err
	}
	_, err := tx.Exec(`ALTER TABLE river_swaps ADD COLUMN report_day INTEGER NOT NULL DEFAULT 0;
		ALTER TABLE river_swaps ADD COLUMN end_cursor INTEGER;
		UPDATE river_swaps SET report_day=p.start_day+1 FROM river_pairs p WHERE p.id=river_swaps.pair_id AND p.start_day>0;`)
	return err
}

type riverPair struct {
	id, kind, place, phase          string
	host, guest                     Resident
	createdDay, startDay, reportDay int64
}

const riverPairQuery = `SELECT p.id,p.kind,p.place,p.phase,p.created_day,p.start_day,COALESCE(shift.report_day,0),
	h.id,h.name,h.location_id,g.id,g.name,g.location_id FROM river_pairs p
	JOIN residents h ON h.id=p.host JOIN residents g ON g.id=p.guest LEFT JOIN river_swaps shift ON shift.pair_id=p.id`

func scanRiverPair(row scanner) (riverPair, error) {
	var p riverPair
	err := row.Scan(&p.id, &p.kind, &p.place, &p.phase, &p.createdDay, &p.startDay, &p.reportDay,
		&p.host.ID, &p.host.Name, &p.host.LocationID, &p.guest.ID, &p.guest.Name, &p.guest.LocationID)
	return p, err
}

func (p riverPair) partner(id string) bool {
	return id == p.host.ID || id == p.guest.ID
}

func (p riverPair) together() bool { return p.host.LocationID == p.guest.LocationID }

func riverText(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit && !strings.ContainsFunc(s, unicode.IsControl)
}

// The resident may propose an exit or a previously visited reach as a destination.
func riverDestinations(ctx context.Context, tx *sql.Tx, r Resident) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,name FROM locations WHERE id<>?1 AND (
		id IN (SELECT location_id FROM events WHERE actor_id=?2 AND kind IN ('join','move')) OR
		id IN (SELECT dest.value FROM world_rules w,json_each(w.definition,'$.locations') loc,
			json_each(loc.value,'$.exits') dest WHERE json_extract(loc.value,'$.id')=?1))`, r.LocationID, r.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

var riverActionText = map[string]int{
	"shop_invite": 40, "shop_accept": 0, "shop_decline": 0, "shop_stock": 16, "shop_collect": 16,
	"shop_order": 120, "shop_serve": 0, "shop_refuse": 0, "shop_cancel": 0, "shop_repay": 0, "shop_shift": 0,
	"trip_invite": 80, "trip_accept": 0, "trip_decline": 0, "trip_wait": 0, "trip_reroute": 80,
	"trip_agree": 0, "trip_keep_route": 0, "trip_arrive": 0, "trip_leave": 0,
	"swapday_invite": 180, "swapday_accept": 180, "swapday_decline": 0, "swapday_report": 200,
}

func riverlifeAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	limit, ok := riverActionText[a.Type]
	if !ok || !identifierPattern.MatchString(a.Target) || (limit == 0 && a.Text != "") || (limit > 0 && !riverText(a.Text, limit)) {
		return invalid("请按河岸生活里给出的行动、对象和文字格式填写。")
	}
	a.Text = strings.TrimSpace(a.Text)
	kind, verb, _ := strings.Cut(a.Type, "_")
	if verb == "invite" {
		return riverInvite(ctx, tx, r, kind, a, e)
	}
	switch a.Type {
	case "shop_serve", "shop_refuse", "shop_cancel", "shop_repay":
		return riverSettle(ctx, tx, r, a, e)
	}
	p, err := scanRiverPair(tx.QueryRowContext(ctx, riverPairQuery+" WHERE p.id=? AND p.kind=?", a.Target, kind))
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("找不到这份邀约。")
	}
	if err != nil {
		return err
	}
	switch verb {
	case "accept", "decline":
		return riverRespond(ctx, tx, r, p, a, e)
	}
	if p.phase != "active" {
		return conflict("这件事目前没有进行。")
	}
	switch kind {
	case "shop":
		return riverTrade(ctx, tx, r, p, a, e)
	case "trip":
		return riverTravel(ctx, tx, r, p, a, e)
	default:
		return riverReport(ctx, tx, r, p, a, e)
	}
}

// Journeys and day shifts occupy both people. A stall stays at its founding reach.
func riverConflicts(ctx context.Context, tx *sql.Tx, r Resident, other string, day int64) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT kind FROM river_pairs p LEFT JOIN river_swaps s ON s.pair_id=p.id
		WHERE (host IN (?1,?2) AND guest IN (?1,?2) AND (phase='pending' OR (kind='shop' AND phase='active' AND place=?3)))
		OR (phase='active' AND (host IN (?1,?2) OR guest IN (?1,?2)) AND (kind='trip' OR (kind='swapday' AND s.report_day>?4)))`,
		r.ID, other, r.LocationID, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	busy := make(map[string]bool)
	for rows.Next() {
		var kind string
		if err = rows.Scan(&kind); err != nil {
			return nil, err
		}
		busy[kind] = true
	}
	return busy, rows.Err()
}

func riverInvite(ctx context.Context, tx *sql.Tx, r Resident, kind string, a Action, e *Event) error {
	if a.Target == r.ID {
		return invalid("请选择另一位居民。")
	}
	var guest string
	err := tx.QueryRowContext(ctx, "SELECT name FROM living_residents WHERE id=? AND location_id=?", a.Target, r.LocationID).Scan(&guest)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("受邀同伴需要与你同在一处。")
	}
	if err != nil {
		return err
	}
	busy, err := riverConflicts(ctx, tx, r, a.Target, e.Day)
	if err != nil {
		return err
	}
	if busy[kind] {
		return conflict("已有同类邀约或双方的安排有冲突。")
	}
	id := kind + "-" + rand.Text()
	if _, err = tx.ExecContext(ctx, `INSERT INTO river_pairs(id,kind,host,guest,place,phase,created_day) VALUES(?,?,?,?,?,'pending',?)`,
		id, kind, r.ID, a.Target, r.LocationID, e.Day); err != nil {
		return err
	}
	e.Target = id
	switch kind {
	case "shop":
		_, err = tx.ExecContext(ctx, "INSERT INTO river_stalls(pair_id,name,keeper) VALUES(?,?,?)", id, a.Text, a.Target)
		e.Text = "邀请" + guest + "合开「" + a.Text + "」，自己筹货，请对方看店。"
	case "trip":
		places, err := riverDestinations(ctx, tx, r)
		if err != nil {
			return err
		}
		dest, ok := places[a.Text]
		if !ok {
			return invalid("请选择相邻或去过的另一处河岸。")
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO river_trips(pair_id,destination) VALUES(?,?)", id, a.Text)
		e.Text = "邀请" + guest + "一同前往" + dest + "。"
		return err
	case "swapday":
		_, err = tx.ExecContext(ctx, "INSERT INTO river_swaps(pair_id,host_duty) VALUES(?,?)", id, a.Text)
		e.Text = "邀请" + guest + "交换一天的差事，递出一张交代。"
	}
	return err
}

func riverRespond(ctx context.Context, tx *sql.Tx, r Resident, p riverPair, a Action, e *Event) error {
	if p.phase != "pending" {
		return conflict("这份邀约已经处理。")
	}
	if strings.HasSuffix(a.Type, "_decline") {
		if !p.partner(r.ID) {
			return conflict("只有约定双方能拒绝或撤回邀约。")
		}
		_, err := tx.ExecContext(ctx, "UPDATE river_pairs SET phase='declined' WHERE id=?", p.id)
		if r.ID == p.host.ID {
			e.Text = "撤回了给" + p.guest.Name + "的邀约。"
		} else {
			e.Text = "婉拒了" + p.host.Name + "的邀约。"
		}
		return err
	}
	if r.ID != p.guest.ID || !p.together() || r.LocationID != p.place {
		return conflict("请受邀居民与发起人在约定的河段碰面后答复。")
	}
	if p.kind == "trip" || p.kind == "swapday" {
		var busy bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM river_pairs p LEFT JOIN river_swaps s ON s.pair_id=p.id WHERE kind=? AND phase='active'
		AND (kind='trip' OR s.report_day>?) AND (host IN (?,?) OR guest IN (?,?)))`,
			p.kind, e.Day, p.host.ID, p.guest.ID, p.host.ID, p.guest.ID).Scan(&busy)
		if err != nil {
			return err
		}
		if busy {
			return conflict("一位同伴正在进行另一份同类约定。")
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE river_pairs SET phase='active',start_day=? WHERE id=?", e.Day, p.id); err != nil {
		return err
	}
	switch p.kind {
	case "shop":
		e.Text = "接下看店的差事，和" + p.host.Name + "一起开张。"
	case "trip":
		e.Text = "答应了" + p.host.Name + "的远行邀请，约好在目的地会合。"
	case "swapday":
		_, err := tx.ExecContext(ctx, `UPDATE river_swaps SET guest_duty=?,report_day=?,start_cursor=(SELECT COALESCE(MAX(id),0) FROM events)
			WHERE pair_id=?`, a.Text, e.Day+1, p.id)
		e.Text = "也留下自己的嘱托，和" + p.host.Name + "交换了今天的差事。"
		return err
	}
	return nil
}
