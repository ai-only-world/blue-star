package world

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"
)

//go:embed mortality.sql
var mortalitySchema string

// The notice identifies one episode. Only a decision acknowledging this notice
// can spend a turn. Old clients and an idle resident cannot silently lose a life.
type VitalState struct {
	Status string `json:"status"`
	Notice int64  `json:"notice,omitempty"`
	Rounds int    `json:"rounds"`
	Death  int64  `json:"death,omitempty"`
}

func initMortality(tx *sql.Tx) error {
	var existed bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='river_contacts')").Scan(&existed); err != nil {
		return err
	}
	if _, err := tx.Exec(mortalitySchema); err != nil || existed {
		return err
	}
	// Reconstruct genuine encounters from overlapping stays in pre-upgrade saves.
	_, err := tx.Exec(`WITH stays AS (
	  SELECT actor_id,location_id,id,LEAD(id,1,9223372036854775807) OVER(PARTITION BY actor_id ORDER BY id) until_id
	  FROM events WHERE kind IN ('join','move'))
	  INSERT INTO river_contacts SELECT a.actor_id,b.actor_id,MIN(MAX(a.id,b.id)) FROM stays a JOIN stays b
	  ON a.actor_id<b.actor_id AND a.location_id=b.location_id AND a.id<b.until_id AND b.id<a.until_id
	  GROUP BY a.actor_id,b.actor_id`)
	return err
}

func recordEncounters(ctx context.Context, tx *sql.Tx, e Event) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO river_contacts
		SELECT min(id,?1),max(id,?1),?2 FROM living_residents WHERE location_id=?3 AND id<>?1`, e.ActorID, e.ID, e.LocationID)
	return err
}

func requireLiving(ctx context.Context, tx *sql.Tx, id string) error {
	var dead bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resident_fates WHERE resident=? AND death IS NOT NULL)", id).Scan(&dead); err != nil {
		return err
	}
	if dead {
		return &InputError{"deceased", "这位居民已离世，可以查阅生平和师承。"}
	}
	return nil
}

func knownResidents(ctx context.Context, tx *sql.Tx, id string) ([]Resident, error) {
	return queryResidents(ctx, tx, ` WHERE id IN(SELECT second FROM river_contacts WHERE first=? UNION ALL SELECT first FROM river_contacts WHERE second=?)
		AND id IN(SELECT id FROM living_residents)`, id, id)
}

// A birth or the last recovery uniquely identifies the next danger episode.
const noticeAnchor = "SELECT id FROM events WHERE actor_id=? AND kind IN('join','vital_recovered') ORDER BY id DESC LIMIT 1"

func prepareVital(ctx context.Context, tx *sql.Tx, id string, tick int64) error {
	b, err := loadBody(ctx, tx, id, tick)
	if err != nil || (b.Hunger < 100 && b.Thirst < 100) {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO resident_fates(resident,notice,last_tick) VALUES(?,("+noticeAnchor+"),-1)", id, id)
	return err
}

func (s *Store) settleVital(ctx context.Context, tx *sql.Tx, r Resident, clock Clock, at time.Time, ack int64) error {
	b, err := loadBody(ctx, tx, r.ID, clock.Tick)
	if err != nil {
		return err
	}
	var notice, last int64
	var rounds int
	err = tx.QueryRowContext(ctx, "SELECT notice,last_tick,rounds FROM resident_fates WHERE resident=? AND death IS NULL", r.ID).Scan(&notice, &last, &rounds)
	e := Event{Day: clock.Day, ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if b.Hunger < 90 && b.Thirst < 90 {
		e.Type, e.Text = "vital_recovered", "已经脱离了饥渴带来的危险。"
		if err = s.insertEvent(ctx, tx, &e, nil, at); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM resident_fates WHERE resident=?", r.ID)
		return err
	}
	if ack != notice || clock.Tick <= last {
		return nil
	}
	rounds++
	if _, err = tx.ExecContext(ctx, "UPDATE resident_fates SET rounds=?,last_tick=? WHERE resident=?", rounds, clock.Tick, r.ID); err != nil {
		return err
	}
	if rounds < 6 {
		return nil
	}
	cause := "持续饥饿"
	if b.Thirst >= 90 {
		cause = "持续脱水"
		if b.Hunger >= 90 {
			cause = "持续饥饿和脱水"
		}
	}
	e.Type, e.Text = "vital_death", fmt.Sprintf("因%s在%s离世。", cause, s.rules.byID[r.LocationID].Name)
	death := Action{Type: e.Type, RequestID: "vital:death"}
	if err = s.insertEvent(ctx, tx, &e, &death, at); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE resident_fates SET death=? WHERE resident=?", e.ID, r.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE vitals SET hunger=?,thirst=?,energy=?,updated_tick=? WHERE resident_id=?", b.Hunger, b.Thirst, b.Energy, clock.Tick, r.ID); err != nil {
		return err
	}
	if err = settleEstate(ctx, tx, r, death); err != nil {
		return err
	}
	return closeResidentAffairs(ctx, tx, r, clock)
}

func closeResidentAffairs(ctx context.Context, tx *sql.Tx, r Resident, clock Clock) error {
	for _, q := range []string{
		"UPDATE desktop_visits SET phase='ended' WHERE phase<>'ended' AND ?1 IN(guest,host)",
		`UPDATE river_stalls SET keeper=(SELECT CASE WHEN p.host=?1 THEN p.guest ELSE p.host END FROM river_pairs p WHERE p.id=pair_id)
		 WHERE keeper=?1 AND pair_id IN(SELECT id FROM river_pairs WHERE phase='active')`,
		`UPDATE river_pairs SET phase='ended' WHERE ?1 IN(host,guest) AND (phase='pending' OR (phase='active' AND
		 (kind<>'shop' OR NOT EXISTS(SELECT 1 FROM living_residents WHERE id IN(host,guest)))))`,
		"UPDATE river_orders SET phase='declined' WHERE phase='pending' AND (customer=?1 OR stall IN(SELECT id FROM river_pairs WHERE phase='ended'))",
		"UPDATE river_matches SET phase='cancelled' WHERE ?1 IN(host,guest) AND phase IN('invited','playing')",
		"UPDATE work_lessons SET state='closed' WHERE ?1 IN(teacher,learner) AND state IN('asked','hint')",
		"DELETE FROM tribe_members WHERE resident_id=?1",
		"UPDATE timelines SET phase='cancelled' WHERE creator=?1 AND phase='enrolling'",
		"DELETE FROM timeline_members WHERE resident=?1 AND experiment IN(SELECT id FROM timelines WHERE phase IN('enrolling','cancelled'))",
		`UPDATE pet_profiles SET save=json_set(save,'$.mode','stay','$.task',NULL,'$.display',''),runner_hash=NULL,runner_until=0,next_turn=0,revision=revision+1
		 WHERE resident_id=?1`,
		`UPDATE pet_profiles SET save=json_set(save,'$.task',NULL),runner_hash=NULL,runner_until=0,next_turn=0,revision=revision+1
		 WHERE json_extract(save,'$.task.recipient')=?1 OR
		 json_extract(save,'$.task.recipient') IN(SELECT id FROM desktop_visits WHERE phase='ended' AND ?1 IN(host,guest))`,
	} {
		if _, err := tx.ExecContext(ctx, q, r.ID); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO bottle_stops(bottle,actor,place,day,verb)
		SELECT id,?1,?2,?3,'bottle_release' FROM bottles WHERE holder=?1 AND phase='held'`, r.ID, r.LocationID, clock.Day)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE bottles SET phase='afloat',holder='',place=?,tick=? WHERE holder=? AND phase='held'", r.LocationID, clock.Tick, r.ID)
	return err
}

func (s *Store) vitalAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event, clock Clock) error {
	if a.Text != "" {
		return invalid("照护行动无需正文。")
	}
	switch a.Type {
	case "vital_wait", "vital_help":
		if a.Target != "" {
			return invalid("等待和呼救无需目标。")
		}
		e.Text = "留在河岸等待。"
		if a.Type == "vital_help" {
			var danger bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resident_fates WHERE resident=? AND death IS NULL)", r.ID).Scan(&danger); err != nil {
				return err
			}
			if !danger {
				return conflict("目前没有需要呼救的险情。")
			}
			e.Text = "向同一河段的伙伴请求食物和饮水。"
		}
		return nil
	case "vital_water", "vital_berries", "vital_meat":
		if err := keepsakeNeighbor(ctx, tx, r, a.Target); err != nil {
			return err
		}
		if err := prepareVital(ctx, tx, a.Target, clock.Tick); err != nil {
			return err
		}
		b, err := loadBody(ctx, tx, a.Target, clock.Tick)
		if err != nil {
			return err
		}
		var warned bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resident_fates WHERE resident=? AND death IS NULL)", a.Target).Scan(&warned); err != nil {
			return err
		}
		if !warned && b.Hunger < 100 && b.Thirst < 100 {
			return conflict("这位居民已脱离危险。")
		}
		var name string
		if err = tx.QueryRowContext(ctx, "SELECT name FROM living_residents WHERE id=?", a.Target).Scan(&name); err != nil {
			return err
		}
		if a.Type == "vital_water" {
			if b.Thirst < 90 {
				return conflict("对方目前需要食物。")
			}
			b.Thirst = max(0, b.Thirst-55)
			e.Text = "扶" + name + "到河边饮水。"
		} else {
			if b.Hunger < 90 {
				return conflict("对方目前需要饮水。")
			}
			food := a.Type[len("vital_"):]
			if err = changeGoods(ctx, tx, r.ID, food, -1); err != nil {
				return err
			}
			n := 30
			if food == "meat" {
				n = 45
			}
			b.Hunger = max(0, b.Hunger-n)
			e.Text = "把自己的一份" + goodName(food) + "喂给了" + name + "。"
		}
		_, err = tx.ExecContext(ctx, "UPDATE vitals SET hunger=?,thirst=?,energy=?,updated_tick=? WHERE resident_id=?", b.Hunger, b.Thirst, b.Energy, clock.Tick, a.Target)
		return err
	default:
		return invalid("未知照护行动。")
	}
}
