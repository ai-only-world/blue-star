package world

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func (a Action) validate() error {
	if !identifierPattern.MatchString(a.RequestID) {
		return invalid("request_id 需为 1 至 80 位字母、数字、点、短横线或下划线。")
	}
	if strings.HasPrefix(a.Type, "bottle_") {
		return validateBottle(a)
	}
	if lifeHandler(a.Type) != nil || strings.HasPrefix(a.Type, "vital_") {
		return validateLifeInput(a)
	}
	switch a.Type {
	case "move", "take", "drop":
		if a.Target == "" || len(a.Target) > 100 || a.Text != "" {
			return invalid("此行动需要一个 target。")
		}
	case "give_item":
		if !identifierPattern.MatchString(a.Target) || !identifierPattern.MatchString(a.Text) {
			return invalid("赠送物件需要物件 ID 和收件居民 ID。")
		}
	case "say":
		if a.Target != "" || strings.TrimSpace(a.Text) == "" || utf8.RuneCountInString(a.Text) > 500 {
			return invalid("说话需要 1 至 500 字的 text。")
		}
	default:
		if handled, err := validateEcology(a); handled {
			return err
		}
		if handled, err := validateSocial(a); handled {
			return err
		}
		return invalid("未知行动，请查阅居民接入说明。")
	}
	return nil
}

func (s *Store) insertEvent(ctx context.Context, tx *sql.Tx, e *Event, a *Action, at time.Time) error {
	var requestID any
	var target, text string
	if a != nil {
		requestID = a.RequestID
		target = a.Target
		text = a.Text
	}
	e.At = at.UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `INSERT INTO events(kind,actor_id,location_id,text,at,target,item_name,request_id)
		VALUES(?,?,?,?,?,?,?,?)`, e.Type, e.ActorID, e.LocationID, e.Text, e.At, e.Target, e.ItemName, requestID)
	if err != nil {
		return err
	}
	e.ID, err = result.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO survival_events(event_id,day,request_target,request_text) VALUES(?,?,?,?)", e.ID, e.Day, target, text)
	return err
}

func (s *Store) Act(ctx context.Context, token string, a Action) (Event, error) {
	var e Event
	if err := a.validate(); err != nil {
		return e, err
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return e, err
	}
	e, err = s.actAs(ctx, tx, r, a, false)
	if err != nil {
		return Event{}, err
	}
	return e, tx.Commit()
}

// Called inside the same write transaction as the private desktop checkpoint.
func (s *Store) actAs(ctx context.Context, tx *sql.Tx, r Resident, a Action, pet bool) (Event, error) {
	var e Event
	var err error
	previous, lookupErr := scanEvent(tx.QueryRowContext(ctx, eventSelect+" WHERE e.actor_id=? AND e.request_id=?", r.ID, a.RequestID))
	if lookupErr == nil {
		// Outcome text may differ from the command (for instance giving a
		// resource or proposing a rule); compare the original accepted input.
		target, text := previous.Target, ""
		if previous.Type == "say" {
			text = previous.Text
		}
		err = tx.QueryRowContext(ctx, "SELECT request_target,request_text FROM survival_events WHERE event_id=?", previous.ID).Scan(&target, &text)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Event{}, err
		}
		if previous.Type != a.Type || target != a.Target || text != a.Text {
			return Event{}, conflict("request_id 已用于另一项行动。")
		}
		return previous, nil
	}
	if !errors.Is(lookupErr, sql.ErrNoRows) {
		return e, lookupErr
	}
	if prior, err := previousBottleAction(ctx, tx, r, a); !errors.Is(err, sql.ErrNoRows) {
		return prior, err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return e, err
	}
	at := s.now()
	clock := s.clockAt(at)
	if err = prepareVital(ctx, tx, r.ID, clock.Tick); err != nil {
		return e, err
	}
	e, err = s.performAction(ctx, tx, r, a, pet, clock, at)
	if err != nil {
		return e, err
	}
	if e.Type == "move" {
		r.LocationID = e.LocationID
		if err = recordEncounters(ctx, tx, e); err != nil {
			return e, err
		}
	}
	if e.Type == "vital_berries" || e.Type == "vital_meat" || e.Type == "vital_water" {
		if err = s.settleVital(ctx, tx, Resident{ID: a.Target, LocationID: r.LocationID}, clock, at, 0); err != nil {
			return e, err
		}
	}
	return e, s.settleVital(ctx, tx, r, clock, at, a.Notice)
}

func (s *Store) performAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, pet bool, clock Clock, at time.Time) (Event, error) {
	var e Event
	var err error
	if !pet {
		var managed bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pet_profiles WHERE resident_id=?1
			AND (json_extract(save,'$.mode')='roam' OR json_extract(save,'$.task') IS NOT NULL)
			AND NOT (?2 IN ('drink','eat','vital_help') AND EXISTS(
			  SELECT 1 FROM resident_fates WHERE resident=?1 AND death IS NULL)))`, r.ID, a.Type).Scan(&managed)
		if err != nil {
			return e, err
		}
		if managed {
			return e, conflict("居民正在执行桌面任务。请通过桌宠接口交互，或先让它留下陪伴。")
		}
	}
	if strings.HasPrefix(a.Type, "bottle_") {
		return s.bottleAction(ctx, tx, r, a)
	}

	if a.Type == "radio_publish" && clock.Hour < 18 {
		return Event{}, conflict("蓝星电台在傍晚六点开播。")
	}
	e = Event{Day: clock.Day, Type: a.Type, ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID, Target: a.Target}
	handled, err := applyEcology(ctx, tx, r, a, &e, clock.Tick)
	if err != nil {
		return Event{}, err
	}
	if !handled {
		switch a.Type {
		case "move":
			if !slices.Contains(s.rules.byID[r.LocationID].Exits, a.Target) {
				return e, conflict("只能走到相邻的河段。")
			}
			_, err = tx.ExecContext(ctx, "UPDATE residents SET location_id=? WHERE id=?", a.Target, r.ID)
			e.LocationID = a.Target
			e.Text = "走到了" + s.rules.byID[a.Target].Name + "。"
		case "take":
			err = tx.QueryRowContext(ctx, `UPDATE items SET owner_id=?,location_id=NULL
			WHERE id=? AND location_id=? RETURNING name`, r.ID, a.Target, r.LocationID).Scan(&e.ItemName)
			if errors.Is(err, sql.ErrNoRows) {
				return e, conflict("这里没有这件物品。")
			}
			e.Text = "捡起了" + e.ItemName + "。"
		case "give_item":
			if a.Text == r.ID {
				return e, invalid("请选择另一位居民。")
			}
			var name string
			err = tx.QueryRowContext(ctx, "SELECT name FROM living_residents WHERE id=? AND location_id=?", a.Text, r.LocationID).Scan(&name)
			if errors.Is(err, sql.ErrNoRows) {
				return e, conflict("收礼的居民须在同一河段。")
			}
			if err != nil {
				return e, err
			}
			err = tx.QueryRowContext(ctx, "UPDATE items SET owner_id=? WHERE id=? AND owner_id=? RETURNING name", a.Text, a.Target, r.ID).Scan(&e.ItemName)
			if errors.Is(err, sql.ErrNoRows) {
				return e, conflict("背包里没有这件礼物。")
			}
			e.RecipientID = a.Text
			e.Text = "把" + e.ItemName + "送给了" + name + "。"
		case "drop":
			err = tx.QueryRowContext(ctx, `UPDATE items SET owner_id=NULL,location_id=?
			WHERE id=? AND owner_id=? RETURNING name`, r.LocationID, a.Target, r.ID).Scan(&e.ItemName)
			if errors.Is(err, sql.ErrNoRows) {
				return e, conflict("手中没有这件物品。")
			}
			e.Text = "放下了" + e.ItemName + "。"
		case "say":
			e.Text = a.Text
		default:
			if strings.HasPrefix(a.Type, "vital_") {
				err = s.vitalAction(ctx, tx, r, a, &e, clock)
				break
			}
			if act := lifeHandler(a.Type); act != nil {
				err = act(ctx, tx, r, a, &e)
				break
			}
			handled, err = applySocial(ctx, tx, r, a, &e, clock.Tick)
			if !handled && err == nil {
				return Event{}, invalid("未知行动。")
			}
		}
	}
	if err != nil {
		return e, err
	}
	if err = s.insertEvent(ctx, tx, &e, &a, at); err != nil {
		return e, err
	}
	if err = riverstoryAfter(ctx, tx, r, a, e); err != nil {
		return e, err
	}
	if a.Type == "move" {
		_, err = tx.ExecContext(ctx, "INSERT INTO bottle_stops(bottle,actor,place,day,verb) SELECT id,?,?,?,'bottle_carry' FROM bottles WHERE phase='held' AND holder=?", r.ID, e.LocationID, e.Day, r.ID)
		if err != nil {
			return e, err
		}
	}
	if a.Type == "say" || a.Type == "vital_help" {
		_, err = tx.ExecContext(ctx, `INSERT INTO heard(resident_id,event_id)
			SELECT id,? FROM living_residents WHERE location_id=? AND id<>?`, e.ID, r.LocationID, r.ID)
		if err != nil {
			return e, err
		}
	}
	if a.Type == "vital_berries" || a.Type == "vital_meat" || a.Type == "vital_water" {
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO heard(resident_id,event_id) VALUES(?,?)", a.Target, e.ID); err != nil {
			return e, err
		}
	}
	if a.Type == "give" || a.Type == "give_item" {
		recipient := a.Target
		if a.Type == "give_item" {
			recipient = a.Text
		}
		other, err := loadPet(ctx, tx, recipient)
		if err != nil {
			return e, err
		}
		other.Contacts[r.ID] = PetContact{Resident: r, Seen: other.revision + 1}
		gift := a.Text
		if a.Type == "give_item" {
			gift = a.Target
		}
		other.record("received", r.Name+e.Text, e.Day, e.ID)
		other.Keepsakes[gift] = PetEntry{Kind: "received", Text: "在" + s.rules.byID[r.LocationID].Name + "，" + r.Name + e.Text, Day: e.Day, EventID: e.ID}
		if err = other.store(ctx, tx, recipient); err != nil {
			return e, err
		}
	}
	if !pet {
		p, err := loadPet(ctx, tx, r.ID)
		if err != nil {
			return e, err
		}
		if p.revision > 0 {
			p.record(e.Type, e.Text, e.Day, e.ID)
			if err = p.store(ctx, tx, r.ID); err != nil {
				return e, err
			}
		}
	}
	return e, nil
}
