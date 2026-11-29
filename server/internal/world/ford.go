package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type fordLayout struct {
	Point  int  `json:"point"`
	Gate   int  `json:"gate"`
	Shared bool `json:"shared"`
}
type fordWave struct {
	Side   int    `json:"side"`
	Lane   int    `json:"lane"`
	Fleet  string `json:"fleet"`
	Actor  string `json:"actor"`
	Opened bool   `json:"opened"`
	Ships  int    `json:"ships"`
	Flag   bool   `json:"flag"`
}
type fordBattle struct {
	Sides   [2]string     `json:"sides"`
	Layouts [2]fordLayout `json:"layouts"`
	Waves   []fordWave    `json:"waves"`
	Result  string        `json:"result"`
}
type fordWar struct {
	id, host, guest, phase string
	day                    int64
	battle                 fordBattle
}

const fordFields = "SELECT id,host,guest,phase,day,state FROM ford_wars "

var fordLanes = [2]string{"浅滩口", "芦苇口"}

func scanFord(row scanner) (fordWar, error) {
	var w fordWar
	var state string
	err := row.Scan(&w.id, &w.host, &w.guest, &w.phase, &w.day, &state)
	if err == nil {
		err = json.Unmarshal([]byte(state), &w.battle)
	}
	return w, err
}
func fordPost(ctx context.Context, tx *sql.Tx, id string) (fordLayout, error) {
	p := fordLayout{Gate: 1}
	err := tx.QueryRowContext(ctx, "SELECT point_lane,gate_lane,shared FROM ford_posts WHERE tribe=?", id).Scan(&p.Point, &p.Gate, &p.Shared)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return p, err
}
func (b *fordBattle) score(side int) (score, turns int) {
	for _, w := range b.Waves {
		if w.Side == side {
			turns++
			if w.Opened {
				score++
			}
			if w.Flag {
				score = 10 - turns
			}
		}
	}
	return
}
func (b *fordBattle) done(side int) bool { s, t := b.score(side); return s >= 8 || t >= 2 }
func (b *fordBattle) launch(side, lane int, fleet, actor string) fordWave {
	p := b.Layouts[1-side]
	gate := p.Gate == lane
	for _, w := range b.Waves {
		if w.Side == side && w.Lane == lane && w.Opened {
			gate = false
		}
	}
	// A gate intercepts the fleet before the tower batteries. Its breach persists.
	hulls := []int{6}
	if fleet == "light" {
		hulls = []int{2, 2, 2}
	}
	if gate {
		hulls = nil
	} else {
		for volley := 0; volley < 2 && len(hulls) > 0; volley++ {
			if lane != p.Point {
				for i := range hulls {
					hulls[i]--
				}
			}
			if lane == p.Point && !p.Shared {
				hulls[0] -= 3
			}
			hulls = slices.DeleteFunc(hulls, func(hp int) bool { return hp <= 0 })
		}
		if p.Shared && len(hulls) > 0 {
			hulls[0] -= 3
			hulls = slices.DeleteFunc(hulls, func(hp int) bool { return hp <= 0 })
		}
	}
	w := fordWave{Side: side, Lane: lane, Fleet: fleet, Actor: actor, Opened: gate, Ships: len(hulls), Flag: len(hulls) > 0}
	b.Waves = append(b.Waves, w)
	return w
}
func fordAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	tribe, name, err := membership(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	if tribe == "" {
		return conflict("请先加入部落。")
	}
	var base string
	if err = tx.QueryRowContext(ctx, "SELECT location_id FROM tribes WHERE id=?", tribe).Scan(&base); err != nil {
		return err
	}
	if base != r.LocationID {
		return conflict("请回部落前哨行动。")
	}
	if a.Type == "ford_towers" || a.Type == "ford_gate" || a.Type == "ford_confluence" {
		p, err := fordPost(ctx, tx, tribe)
		if err != nil {
			return err
		}
		if a.Type == "ford_towers" {
			p.Point = 1 - p.Point
		} else if a.Type == "ford_confluence" {
			p.Shared = !p.Shared
		} else {
			p.Gate = 1 - p.Gate
		}
		_, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO ford_posts(tribe,point_lane,gate_lane,shared) VALUES(?,?,?,?)", tribe, p.Point, p.Gate, p.Shared)
		point := fordLanes[p.Point]
		if p.Shared {
			point = "汇流处"
		}
		e.Text = "调整前哨：点射塔在" + point + "，木栅在" + fordLanes[p.Gate] + "。"
		return err
	}
	if a.Type == "ford_invite" || a.Type == "ford_practice" {
		target := a.Target
		practice := a.Type == "ford_practice"
		if practice {
			target = tribe
		} else if target == tribe {
			return invalid("请选择其他部落。")
		}
		var guest string
		if err = tx.QueryRowContext(ctx, "SELECT name FROM tribes WHERE id=?", target).Scan(&guest); errors.Is(err, sql.ErrNoRows) {
			return conflict("找不到受邀部落。")
		} else if err != nil {
			return err
		}
		var busy bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM ford_wars WHERE phase IN ('playing','invited') AND day>=? AND (host=? OR guest=? OR host=? OR guest=?))", e.Day-1, tribe, tribe, target, target).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return conflict("前哨已有约战。")
		}
		b := fordBattle{Sides: [2]string{name, guest}}
		phase := "invited"
		e.Text = "向「" + guest + "」发起河湾约战。"
		if practice {
			p, err := fordPost(ctx, tx, tribe)
			if err != nil {
				return err
			}
			b.Layouts = [2]fordLayout{p, p}
			phase = "playing"
			e.Text = "在自家前哨开启试攻。"
		}
		data, _ := json.Marshal(b)
		return tx.QueryRowContext(ctx, "INSERT INTO ford_wars(id,host,guest,phase,day,state) VALUES('ford-'||lower(hex(randomblob(8))),?,?,?,?,?) RETURNING id", tribe, target, phase, e.Day, string(data)).Scan(&e.Target)
	}
	parts := strings.Split(a.Target, "/")
	w, err := scanFord(tx.QueryRowContext(ctx, fordFields+"WHERE id=?", parts[0]))
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("找不到这场约战。")
	}
	if err != nil {
		return err
	}
	if (tribe != w.host && tribe != w.guest) || e.Day > w.day+1 {
		return conflict("约战不可参与。")
	}
	b := &w.battle
	side := 0
	if tribe != w.host {
		side = 1
	}
	switch a.Type {
	case "ford_accept", "ford_cancel":
		if w.phase != "invited" || (a.Type == "ford_accept" && side != 1) {
			return conflict("邀请已失效。")
		}
		if a.Type == "ford_cancel" {
			w.phase = "closed"
			e.Text = "结束了这次邀约。"
		} else {
			w.phase = "playing"
			for i, id := range []string{w.host, w.guest} {
				b.Layouts[i], err = fordPost(ctx, tx, id)
				if err != nil {
					return err
				}
			}
			e.Text = "双方锁定前哨，河湾夺旗开战。"
		}
	case "ford_launch":
		if w.phase != "playing" || b.done(side) || len(parts) != 4 || (parts[1] != "0" && parts[1] != "1") || (parts[2] != "light" && parts[2] != "heavy") {
			return conflict("这一波无法出击。")
		}
		_, turns := b.score(side)
		if parts[3] != fmt.Sprint(turns+1) {
			return conflict("已有同伴出击，请重新观察战况。")
		}
		lane := 0
		if parts[1] == "1" {
			lane = 1
		}
		wave := b.launch(side, lane, parts[2], r.Name)
		e.Text = "从" + fordLanes[lane] + "出击，船队被拦下。"
		if wave.Opened {
			e.Text = "在" + fordLanes[lane] + "打开木栅，为后续船队开路。"
		}
		if wave.Flag {
			e.Text = "从" + fordLanes[lane] + "突破前哨，夺得战旗。"
		}
		if b.done(side) && (w.host == w.guest || b.done(1-side)) {
			w.phase = "finished"
			x, _ := b.score(0)
			y, _ := b.score(1)
			switch {
			case w.host == w.guest:
				b.Result = "试攻结束"
			case x == y:
				b.Result = "双方战平"
			case x > y:
				b.Result = b.Sides[0] + "取得渡口旗权"
			default:
				b.Result = b.Sides[1] + "取得渡口旗权"
			}
			e.Text += " " + b.Result
		}
	default:
		return invalid("未知前哨行动。")
	}
	data, _ := json.Marshal(b)
	e.Target = w.id
	_, err = tx.ExecContext(ctx, "UPDATE ford_wars SET phase=?,state=?,settled_event=(SELECT COALESCE(MAX(id),0)+1 FROM events) WHERE id=?", w.phase, string(data), w.id)
	return err
}
func fordView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	var flag string
	err := tx.QueryRowContext(ctx, "SELECT json_extract(state,'$.result') FROM ford_wars WHERE phase='finished' AND host<>guest AND json_extract(state,'$.result')<>'双方战平' ORDER BY settled_event DESC LIMIT 1").Scan(&flag)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if flag != "" {
		v.Entries = append(v.Entries, LifeEntry{ID: "ford-flag", Kind: "ford_flag", Title: "渡口旗权", Text: flag})
	}
	tribe := ""
	if r != nil {
		err := tx.QueryRowContext(ctx, "SELECT m.tribe_id FROM tribe_members m JOIN tribes t ON t.id=m.tribe_id WHERE m.resident_id=? AND t.location_id=?", r.ID, r.LocationID).Scan(&tribe)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	add := func(t, target, label string) {
		v.Choices = append(v.Choices, LifeChoice{Type: "ford_" + t, Target: target, Label: label})
	}
	rows, err := tx.QueryContext(ctx, fordFields+"WHERE (phase IN ('playing','invited') AND day>=?) OR id IN (SELECT id FROM ford_wars WHERE phase='finished' ORDER BY rowid DESC LIMIT 24) ORDER BY rowid DESC", day-1)
	if err != nil {
		return err
	}
	defer rows.Close()
	busy := map[string]bool{}
	for rows.Next() {
		w, err := scanFord(rows)
		if err != nil {
			return err
		}
		b := w.battle
		title := b.Sides[0] + " × " + b.Sides[1]
		if w.host == w.guest {
			title = b.Sides[0] + " · 前哨试攻"
		}
		if w.phase == "invited" {
			for i, id := range []string{w.host, w.guest} {
				b.Layouts[i], err = fordPost(ctx, tx, id)
				if err != nil {
					return err
				}
			}
		}
		status := map[string]string{"playing": "交战中", "invited": "等待应战", "finished": b.Result}[w.phase]
		v.Entries = append(v.Entries, LifeEntry{ID: w.id, Kind: "ford", Title: title, Text: status, Ford: &b, Day: w.day})
		if w.phase == "finished" {
			continue
		}
		busy[w.host] = true
		busy[w.guest] = true
		if tribe != w.host && tribe != w.guest {
			continue
		}
		if w.phase == "invited" {
			if tribe == w.guest {
				add("accept", w.id, "接受河湾约战")
			}
			add("cancel", w.id, "结束邀约")
			continue
		}
		side := 0
		if tribe != w.host {
			side = 1
		}
		if b.done(side) {
			continue
		}
		_, turns := b.score(side)
		for lane, l := range fordLanes {
			for _, f := range []string{"light", "heavy"} {
				fleet := "三艘轻舟"
				if f == "heavy" {
					fleet = "一艘大舟"
				}
				add("launch", fmt.Sprintf("%s/%d/%s/%d", w.id, lane, f, turns+1), "派"+fleet+"从"+l+"出击")
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if tribe == "" {
		return nil
	}
	p, err := fordPost(ctx, tx, tribe)
	if err != nil {
		return err
	}
	add("towers", "", "将投石台换到"+fordLanes[p.Point])
	if p.Shared {
		add("confluence", "", "将点射塔移回入口")
	} else {
		add("confluence", "", "将点射塔移到汇流处，两路各能射击一次")
	}
	add("gate", "", "将木栅移到"+fordLanes[1-p.Gate])
	if busy[tribe] {
		return nil
	}
	add("practice", "", "试攻本部落前哨")
	peers, err := tx.QueryContext(ctx, "SELECT id,name FROM tribes WHERE id<>? ORDER BY id", tribe)
	if err != nil {
		return err
	}
	defer peers.Close()
	for peers.Next() {
		var id, n string
		if err = peers.Scan(&id, &n); err != nil {
			return err
		}
		if !busy[id] {
			add("invite", id, "向"+n+"发起河湾约战")
		}
	}
	return peers.Err()
}
