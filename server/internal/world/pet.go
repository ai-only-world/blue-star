package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

type PetTask struct {
	Kind      string `json:"kind"`
	Text      string `json:"text,omitempty"`
	Home      string `json:"home"`
	Item      string `json:"item,omitempty"`
	Recipient string `json:"recipient,omitempty"`
	FoundAt   string `json:"found_at,omitempty"`
}

type PetPlace struct {
	Exits []string `json:"exits"`
	Seen  int64    `json:"seen"`
}

type PetContact struct {
	Resident
	Seen int64 `json:"seen"`
}

type PetEntry struct {
	Day     int64  `json:"day"`
	Text    string `json:"text"`
	Kind    string `json:"kind"`
	EventID int64  `json:"event_id,omitempty"`
}

// Private across the world, shared across this resident's paired devices.
type PetSave struct {
	Keepsakes map[string]PetEntry   `json:"keepsakes"`
	Mode      string                `json:"mode"`
	Coat      string                `json:"coat"`
	Display   string                `json:"display"`
	Task      *PetTask              `json:"task"`
	Places    map[string]PetPlace   `json:"places"`
	Contacts  map[string]PetContact `json:"contacts"`
	Journal   []PetEntry            `json:"journal"`
	Cursor    int64                 `json:"cursor"`
}
type petProfile struct {
	PetSave
	revision, until, next int64
	holder                []byte
}
type PetState struct {
	Visit      *DesktopVisit `json:"visit,omitempty"`
	Friends    []Resident    `json:"friends,omitempty"`
	Highlights []Event       `json:"highlights,omitempty"`
	PetSave
	Observation Observation `json:"observation"`
	Revision    int64       `json:"revision"`
	Runner      string      `json:"runner"`
	WaitMS      int64       `json:"wait_ms"`
}

func loadPet(ctx context.Context, tx *sql.Tx, id string) (petProfile, error) {
	p := petProfile{PetSave: PetSave{Keepsakes: map[string]PetEntry{}, Mode: "stay", Coat: "river", Places: map[string]PetPlace{}, Contacts: map[string]PetContact{}, Journal: []PetEntry{}}}
	var data []byte
	err := tx.QueryRowContext(ctx, `SELECT save,revision,runner_hash,runner_until,next_turn FROM pet_profiles WHERE resident_id=?`, id).Scan(&data, &p.revision, &p.holder, &p.until, &p.next)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p.PetSave)
	return p, err
}
func (p *petProfile) store(ctx context.Context, tx *sql.Tx, id string) error {
	var dead bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resident_fates WHERE resident=? AND death IS NOT NULL)", id).Scan(&dead); err != nil {
		return err
	}
	if dead {
		p.Mode, p.Task, p.Display, p.holder, p.until, p.next = "stay", nil, "", nil, 0, 0
	}
	if p.Display != "" {
		label, err := heldLabel(ctx, tx, id, p.Display)
		if err != nil {
			return err
		}
		if label == "" {
			p.Display = ""
		}
	}
	data, err := json.Marshal(p.PetSave)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO pet_profiles(resident_id,save,revision,runner_hash,runner_until,next_turn)
		VALUES(?,?,?,?,?,?) ON CONFLICT(resident_id) DO UPDATE SET save=excluded.save,revision=excluded.revision,
		runner_hash=excluded.runner_hash,runner_until=excluded.runner_until,next_turn=excluded.next_turn`,
		id, string(data), p.revision+1, p.holder, p.until, p.next)
	return err
}
func (p *petProfile) record(kind, text string, day, id int64) {
	p.Journal = append(p.Journal, PetEntry{Day: day, Text: text, Kind: kind, EventID: id})
	if len(p.Journal) > 32 {
		p.Journal = p.Journal[len(p.Journal)-32:]
	}
}
func owns(o Observation, item string) bool {
	if slices.ContainsFunc(o.Inventory, func(v Item) bool { return v.ID == item }) {
		return true
	}
	return len(o.Survival.Packs) > 0 && o.Survival.Packs[0].Goods[item] > 0
}

// Read ownership after the action has been applied, before committing the
// shelf or the return entry for the same action.
func heldLabel(ctx context.Context, tx *sql.Tx, resident, item string) (string, error) {
	if validGood(item) {
		n, err := goodsCount(ctx, tx, resident, item)
		if err != nil || n == 0 {
			return "", err
		}
		return goodName(item), nil
	}
	var label string
	err := tx.QueryRowContext(ctx, "SELECT name FROM items WHERE owner_id=? AND id=?", resident, item).Scan(&label)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return label, err
}

func (s *Store) PetState(ctx context.Context, token string) (PetState, error) {
	var state PetState
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return state, err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return state, err
	}
	p, err := loadPet(ctx, tx, r.ID)
	if err != nil {
		return state, err
	}
	o, err := s.observeResident(ctx, tx, r, p.Cursor)
	if err != nil {
		return state, err
	}
	now := s.now().UnixMilli()
	state = PetState{PetSave: p.PetSave, Revision: p.revision, Observation: o, Runner: "free", WaitMS: max(0, p.next-now)}
	state.Visit, err = currentVisit(ctx, tx, r.ID, token, now)
	if err != nil {
		return state, err
	}
	state.Friends, err = knownResidents(ctx, tx, r.ID)
	if err != nil {
		return state, err
	}
	for i := range state.Friends {
		state.Friends[i].LocationID = ""
	}
	state.Highlights, err = residentHighlights(ctx, tx, r.ID, 4)
	if err != nil {
		return state, err
	}
	if p.until > now {
		device := sha256.Sum256([]byte(token))
		if bytes.Equal(device[:], p.holder) {
			state.Runner = "here"
		} else {
			state.Runner = "elsewhere"
		}
	}
	if state.Display != "" && !owns(o, state.Display) {
		state.Display = ""
	}
	return state, nil
}

type PetCommand struct {
	Notice    int64  `json:"notice,omitempty"`
	RequestID string `json:"request_id"`
	Kind      string `json:"kind"`
	Target    string `json:"target,omitempty"`
	Recipient string `json:"recipient,omitempty"`
	Text      string `json:"text,omitempty"`
}

// Every explicit command has a permanent deduplication key, including mode
// changes. Retrying an old pause must never cancel a later outing.
func (s *Store) CommandPet(ctx context.Context, token string, c PetCommand) error {
	if !identifierPattern.MatchString(c.RequestID) || len(c.Target) > 100 || len(c.Recipient) > 80 || utf8.RuneCountInString(c.Text) > 300 {
		return invalid("请检查请求编号、物件、收件人和委托字数。")
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	var prior string
	err = tx.QueryRowContext(ctx, "SELECT command FROM pet_receipts WHERE resident_id=? AND request_id=?", r.ID, c.RequestID).Scan(&prior)
	if err == nil {
		if prior != string(body) {
			return conflict("请求编号已用于另一项指令。")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return err
	}
	p, err := loadPet(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	o, err := s.observeResident(ctx, tx, r, p.Cursor)
	if err != nil {
		return err
	}
	day := o.Survival.Clock.Day
	switch c.Kind {
	case "visit_knock", "visit_open", "visit_end", "visit_greet", "visit_meet", "visit_show", "visit_give":
		if err = s.visitCommand(ctx, tx, r, token, &p, c); err != nil {
			return err
		}
	case "outing", "gift", "errand", "bottle_send", "bottle_find":
		if p.Task != nil {
			return conflict("还有一件委托在进行。可先选择「留下陪我」结束它。")
		}
		task := &PetTask{Kind: c.Kind, Home: r.LocationID, Text: strings.TrimSpace(c.Text)}
		switch c.Kind {
		case "bottle_send":
			if err = validateBottle(Action{Type: "bottle_cast", Target: c.Target, Text: c.Text}); err != nil {
				return err
			}
			if c.Target != "" && !slices.ContainsFunc(o.Inventory, func(i Item) bool { return i.ID == c.Target }) {
				return conflict("背包中没有这件物件。")
			}
			task.Item = c.Target
			p.record("task", "记下了放流漂流瓶的委托。", day, 0)
		case "bottle_find":
			p.record("task", "答应沿岸寻找漂流瓶。", day, 0)
		case "gift":
			if !owns(o, c.Target) {
				return conflict("背包中没有这件礼物。")
			}
			if c.Recipient == r.ID || !identifierPattern.MatchString(c.Recipient) {
				return invalid("请选择收礼的居民。")
			}
			var name string
			err = tx.QueryRowContext(ctx, "SELECT name FROM living_residents WHERE id=?", c.Recipient).Scan(&name)
			if errors.Is(err, sql.ErrNoRows) {
				return invalid("找不到这位收礼人。")
			}
			if err != nil {
				return err
			}
			task.Item, task.Recipient = c.Target, c.Recipient
			p.record("task", "记下了带给"+name+"的礼物。", day, 0)
		case "errand":
			if task.Text == "" {
				return invalid("请写下委托。")
			}
			p.record("task", task.Text, day, 0)
		case "outing":
			p.record("task", "答应去河边挑一件纪念品，再带回"+o.Location.Name+"。", day, 0)
		}
		p.Task = task
		p.next = 0
	case "stay", "roam":
		if p.Task != nil && c.Kind == "roam" {
			return conflict("请先结束当前委托。")
		}
		if p.Task != nil {
			p.record("cancel", "结束了上一次委托，已经取得的物品仍在背包里。", day, 0)
		}
		p.Mode, p.Task, p.holder, p.until, p.next = c.Kind, nil, nil, 0, 0
	case "bottle_pick", "bottle_release", "bottle_note", "bottle_withdraw", "bottle_revise", "bottle_swap":
		if p.Task != nil {
			return conflict("请先结束当前委托。")
		}
		action := Action{Notice: c.Notice, RequestID: "pet:bottle:" + c.RequestID, Type: c.Kind, Target: c.Target, Text: c.Text}
		if err = validateBottle(action); err != nil {
			return err
		}
		e, err := s.actAs(ctx, tx, r, action, true)
		if err != nil {
			return err
		}
		p.record(c.Kind, e.Text, day, e.ID)
	case "feed":
		if c.Target != "berries" && c.Target != "meat" {
			return invalid("可喂食浆果或肉。")
		}
		lastReserved := p.Task != nil && p.Task.Item == c.Target && o.Survival.Packs[0].Goods[c.Target] == 1
		if lastReserved && o.Survival.Bodies[0].Vital == nil {
			return conflict("最后一份已留给这次委托。")
		}
		event, err := s.actAs(ctx, tx, r, Action{Notice: c.Notice, RequestID: "pet:feed:" + c.RequestID, Type: "eat", Target: c.Target}, true)
		if err != nil {
			return err
		}
		p.record("eat", event.Text, event.Day, event.ID)
		if lastReserved {
			p.Task = nil
			p.record("cancel", "原先留下的口粮已经吃下，收起了这次委托。", day, event.ID)
		}
	case "display":
		if c.Target != "" && !owns(o, c.Target) {
			return conflict("只能摆出自己背包里的物品。")
		}
		p.Display = c.Target
	case "coat":
		if !slices.Contains([]string{"river", "amber", "mist"}, c.Target) {
			return invalid("请选择已有毛色。")
		}
		p.Coat = c.Target
	default:
		return invalid("未知桌宠指令。")
	}
	if err = p.store(ctx, tx, r.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO pet_receipts VALUES(?,?,?)", r.ID, c.RequestID, string(body)); err != nil {
		return err
	}
	return tx.Commit()
}
