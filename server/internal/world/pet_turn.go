package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Claim before inference. The chosen token never leaves the service.
// A stale result cannot commit after a device handoff or a new instruction.
func (s *Store) ClaimPet(ctx context.Context, token string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return err
	}
	p, err := loadPet(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	if p.Mode == "stay" && p.Task == nil {
		return conflict("居民正在桌面陪伴。")
	}
	device := sha256.Sum256([]byte(token))
	now := s.now().UnixMilli()
	if p.until > now && !bytes.Equal(p.holder, device[:]) {
		return conflict("另一台设备正在照料居民。")
	}
	duration := int64(18000)
	if p.Task != nil && p.Task.Kind == "errand" {
		duration = 75000
	}
	_, err = tx.ExecContext(ctx, "UPDATE pet_profiles SET runner_hash=?,runner_until=? WHERE resident_id=?", device[:], now+duration, r.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

type PetTurn struct {
	Notice   int64   `json:"notice,omitempty"`
	Revision int64   `json:"revision"`
	Cursor   int64   `json:"cursor"`
	Action   *Action `json:"action"`
	Note     string  `json:"note,omitempty"`
	Finish   bool    `json:"finish,omitempty"`
}

func (s *Store) StepPet(ctx context.Context, token string, turn PetTurn) error {
	if turn.Cursor < 0 || utf8.RuneCountInString(turn.Note) > 300 {
		return invalid("请检查感知游标和记忆字数。")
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
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return err
	}
	p, err := loadPet(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	device := sha256.Sum256([]byte(token))
	now := s.now().UnixMilli()
	if p.revision != turn.Revision || p.until <= now || !bytes.Equal(device[:], p.holder) || p.next > now {
		return conflict("行动进度或执行设备已变化，请重新观察。")
	}
	task := p.Task
	if turn.Finish && (task == nil || task.Kind != "errand" || turn.Action != nil || strings.TrimSpace(turn.Note) == "") {
		return invalid("只有自由委托可附上结论并结束。")
	}
	o, err := s.observeResident(ctx, tx, r, p.Cursor)
	if err != nil {
		return err
	}
	if turn.Cursor < p.Cursor || turn.Cursor > o.Cursor {
		return conflict("感知游标已经变化。")
	}
	p.Cursor = turn.Cursor
	p.Places[r.LocationID] = PetPlace{Exits: o.Location.Exits, Seen: p.revision + 1}
	for _, peer := range o.Nearby {
		p.Contacts[peer.ID] = PetContact{Resident: peer, Seen: p.revision + 1}
	}
	for _, message := range o.Heard {
		if message.ID <= turn.Cursor {
			p.record("heard", message.ActorName+"：“"+message.Text+"”", message.Day, message.ID)
		}
	}
	day := o.Survival.Clock.Day
	p.next = now + 5000
	if task == nil {
		p.next = now + min(int64(12000), max(int64(5000), s.daySeconds*1000/24))
	}
	if task != nil && task.Kind == "rendezvous" {
		v, err := currentVisit(ctx, tx, r.ID, token, now)
		if err != nil {
			return err
		}
		if v == nil || v.ID != task.Recipient {
			p.Task = nil
			turn.Action = nil
			turn.Notice = 0
		}
	}
	if turn.Action == nil && !turn.Finish && o.Survival.Bodies[0].Vital != nil && turn.Notice != 0 {
		turn.Action = &Action{Type: "vital_wait"}
	}
	if turn.Action != nil {
		a := *turn.Action
		if turn.Notice != 0 {
			a.Notice = turn.Notice
		}
		// This revision uniquely identifies one turn. The world event and the
		// incremented revision commit together, even if the response is lost.
		a.RequestID = strconv.FormatInt(p.revision, 10)
		if err = a.validate(); err != nil {
			return err
		}
		a.RequestID = "pet:turn:" + a.RequestID
		e, err := s.actAs(ctx, tx, r, a, true)
		if err != nil {
			return err
		}
		p.record(e.Type, e.Text, e.Day, e.ID)
		if err = s.advancePetTask(ctx, tx, &p, o, a, e, turn.Note); err != nil {
			return err
		}
	}
	if turn.Note != "" {
		p.record("memory", turn.Note, day, 0)
	}
	if turn.Finish {
		p.Task = nil
	}
	if p.Task == nil && p.Mode == "stay" {
		p.holder = nil
		p.until = 0
		p.next = 0
	}
	if err = p.store(ctx, tx, r.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) advancePetTask(ctx context.Context, tx *sql.Tx, p *petProfile, o Observation, a Action, e Event, note string) error {
	t := p.Task
	if t == nil {
		return nil
	}
	switch t.Kind {
	case "rendezvous":
		if e.LocationID == "bend" {
			p.Task = nil
			p.record("return", "已到柳湾赴约。", e.Day, e.ID)
		}
	case "bottle_send":
		if a.Type == "bottle_cast" {
			p.Task = nil
		}
	case "bottle_find":
		if a.Type == "bottle_pick" {
			p.Task = nil
		}
	case "outing":
		if t.Item == "" && (e.Type == "take" || e.Type == "gather") && (o.Location.ID != t.Home || len(o.Location.Exits) == 0) {
			t.Item, t.FoundAt = e.Target, o.Location.Name
			if note == "" {
				note = "在" + t.FoundAt + "，" + e.Text
			}
			p.Keepsakes[e.Target] = PetEntry{Kind: "find", Text: note, Day: e.Day, EventID: e.ID}
		}
		if t.Item == "" || e.LocationID != t.Home {
			return nil
		}
		label, err := heldLabel(ctx, tx, o.Self.ID, t.Item)
		if err != nil {
			return err
		}
		if label == "" {
			t.Item, t.FoundAt = "", ""
			return nil
		}
		p.record("return", "从"+t.FoundAt+"带回了"+label+"，回到了"+s.rules.byID[t.Home].Name+"。", e.Day, e.ID)
		p.Task = nil
	case "gift":
		gaveGood := a.Type == "give" && a.Target == t.Recipient && a.Text == t.Item
		gaveItem := a.Type == "give_item" && a.Target == t.Item && a.Text == t.Recipient
		if gaveGood || gaveItem {
			p.record("delivered", e.Text, e.Day, e.ID)
			p.Task = nil
		}
	}
	return nil
}
