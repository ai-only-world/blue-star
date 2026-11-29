package world

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"
)

const visitGrace = 90 * time.Second
const knockDuration = 5 * time.Minute

type VisitPeer struct {
	Resident
	Coat string `json:"coat"`
}
type DesktopVisit struct {
	ID          string    `json:"id"`
	Phase       string    `json:"phase"`
	Guest       VisitPeer `json:"guest"`
	Host        VisitPeer `json:"host"`
	Here        bool      `json:"here"`
	ExpiresInMS int64     `json:"expires_in_ms"`
	Meeting     string    `json:"meeting,omitempty"`
	ShownItem   string    `json:"shown_item,omitempty"`
	ShownName   string    `json:"shown_name,omitempty"`
	ShownBy     string    `json:"shown_by,omitempty"`
	Greeting    string    `json:"greeting,omitempty"`
}

func currentVisit(ctx context.Context, tx *sql.Tx, id, token string, now int64) (*DesktopVisit, error) {
	var v DesktopVisit
	var guestDevice, hostDevice []byte
	err := tx.QueryRowContext(ctx, `SELECT v.id,v.phase,g.id,g.name,g.location_id,COALESCE(json_extract(gp.save,'$.coat'),'river'),
		h.id,h.name,h.location_id,COALESCE(json_extract(hp.save,'$.coat'),'river'),guest_device,host_device,
		meeting,shown_item,shown_name,shown_by,greeting,MIN(guest_until,host_until)-?2 FROM desktop_visits v JOIN residents g ON g.id=v.guest JOIN residents h ON h.id=v.host
		LEFT JOIN pet_profiles gp ON gp.resident_id=v.guest LEFT JOIN pet_profiles hp ON hp.resident_id=v.host
		WHERE ?1 IN(v.host,v.guest) AND phase<>'ended' AND guest_until>?2 AND host_until>?2 ORDER BY v.rowid DESC LIMIT 1`, id, now).
		Scan(&v.ID, &v.Phase, &v.Guest.ID, &v.Guest.Name, &v.Guest.LocationID, &v.Guest.Coat, &v.Host.ID, &v.Host.Name, &v.Host.LocationID, &v.Host.Coat,
			&guestDevice, &hostDevice, &v.Meeting, &v.ShownItem, &v.ShownName, &v.ShownBy, &v.Greeting, &v.ExpiresInMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	device := sha256.Sum256([]byte(token))
	v.Here = (id == v.Guest.ID && bytes.Equal(guestDevice, device[:])) || (id == v.Host.ID && (v.Phase == "knocking" || bytes.Equal(hostDevice, device[:])))
	return &v, nil
}

// Heartbeats only renew the side bound to this device and never revive an
// expired visit. A closed laptop returns home without a background scheduler.
func (s *Store) PulseVisit(ctx context.Context, token, id string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return err
	}
	device := sha256.Sum256([]byte(token))
	now := s.now().UnixMilli()
	_, err = tx.ExecContext(ctx, `UPDATE desktop_visits SET
		guest_until=CASE WHEN guest=?2 AND guest_device=?3 THEN ?4 ELSE guest_until END,
		host_until=CASE WHEN host=?2 AND host_device=?3 THEN ?4 ELSE host_until END
		WHERE id=?1 AND ?2 IN(guest,host) AND phase='visiting' AND MIN(guest_until,host_until)>?5`, id, r.ID, device[:], now+visitGrace.Milliseconds(), now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) visitCommand(ctx context.Context, tx *sql.Tx, r Resident, token string, p *petProfile, c PetCommand) error {
	at := s.now()
	now := at.UnixMilli()
	clock := s.clockAt(at)
	device := sha256.Sum256([]byte(token))
	if c.Kind == "visit_knock" || c.Kind == "visit_open" {
		var paired bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pet_devices WHERE resident_id=? AND token_hash=?)", r.ID, device[:]).Scan(&paired); err != nil {
			return err
		}
		if !paired {
			return conflict("请从已配对的桌宠敲门或开门。")
		}
	}
	v, err := currentVisit(ctx, tx, r.ID, token, now)
	if err != nil {
		return err
	}
	e := Event{Day: clock.Day, ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID, Type: c.Kind}
	if c.Kind == "visit_knock" {
		if v != nil {
			return conflict("请先结束当前来访。")
		}
		var name string
		err = tx.QueryRowContext(ctx, `SELECT h.name FROM living_residents h JOIN river_contacts m ON m.first=min(h.id,?1)
			AND m.second=max(h.id,?1) WHERE h.id=?2`, r.ID, c.Target).Scan(&name)
		if err != nil {
			return keepsakeMissing(err, "请选择你曾经见过的在世居民。")
		}
		other, err := currentVisit(ctx, tx, c.Target, "", now)
		if err != nil {
			return err
		}
		if other != nil {
			return conflict("朋友正有一场来访，稍后再敲门。")
		}
		until := now + knockDuration.Milliseconds()
		e.Target = "door-" + rand.Text()
		e.Text = "敲响了" + name + "的桌边小门。"
		_, err = tx.ExecContext(ctx, `INSERT INTO desktop_visits(id,guest,host,guest_device,phase,guest_until,host_until) VALUES(?,?,?,?,'knocking',?,?)`, e.Target, r.ID, c.Target, device[:], until, until)
		if err != nil {
			return err
		}
	} else {
		if v == nil || v.ID != c.Target {
			return conflict("这场来访已经结束。")
		}
		e.Target = v.ID
		peer := v.Guest
		if r.ID == v.Guest.ID {
			peer = v.Host
		}
		if !v.Here && c.Kind != "visit_end" {
			return conflict("请在接待这次来访的设备上操作。")
		}
		switch c.Kind {
		case "visit_open":
			if v.Phase != "knocking" || r.ID != v.Host.ID {
				return conflict("请等待主人开门。")
			}
			until := now + visitGrace.Milliseconds()
			_, err = tx.ExecContext(ctx, "UPDATE desktop_visits SET phase='visiting',host_device=?,guest_until=?,host_until=? WHERE id=?", device[:], until, until, v.ID)
			e.Text = "打开小门，迎来了" + peer.Name + "。"
		case "visit_end":
			_, err = tx.ExecContext(ctx, "UPDATE desktop_visits SET phase='ended' WHERE id=?", v.ID)
			if err == nil {
				_, err = tx.ExecContext(ctx, `UPDATE pet_profiles SET save=json_set(save,'$.task',NULL),runner_hash=NULL,runner_until=0,next_turn=0,revision=revision+1 WHERE json_extract(save,'$.task.kind')='rendezvous' AND json_extract(save,'$.task.recipient')=?`, v.ID)
			}
			if p.Task != nil && p.Task.Kind == "rendezvous" {
				p.Task = nil
			}
			e.Text = "向" + peer.Name + "挥手，收起了桌边小门。"
		default:
			if v.Phase != "visiting" {
				return conflict("等朋友开门后再一起行动。")
			}
			switch c.Kind {
			case "visit_greet":
				e.Text = "向" + peer.Name + "挥了挥手。"
				_, err = tx.ExecContext(ctx, "UPDATE desktop_visits SET greeting=? WHERE id=?", r.Name+e.Text, v.ID)
			case "visit_show":
				var name string
				name, err = heldLabel(ctx, tx, r.ID, c.Text)
				if err == nil && name == "" {
					return conflict("背包里没有这件物品。")
				}
				if err == nil {
					_, err = tx.ExecContext(ctx, "UPDATE desktop_visits SET shown_item=?,shown_name=?,shown_by=? WHERE id=?", c.Text, name, r.ID, v.ID)
				}
				e.Text = "向" + peer.Name + "展示了「" + name + "」。"
			case "visit_meet":
				if p.Task != nil {
					return conflict("请先结束手中的委托，再去赴约。")
				}
				if _, ok := s.rules.byID["bend"]; !ok {
					return conflict("这颗蓝星没有柳湾。")
				}
				_, err = tx.ExecContext(ctx, "UPDATE desktop_visits SET meeting='bend' WHERE id=?", v.ID)
				e.Text = "约" + peer.Name + "在柳湾会面。"
				if r.LocationID != "bend" {
					p.Task = &PetTask{Kind: "rendezvous", Home: r.LocationID, Recipient: v.ID}
					p.next = 0
				}
			case "visit_give":
				if p.Task != nil {
					return conflict("请先完成手中的委托再交付礼物。")
				}
				a := Action{RequestID: "pet:visit:" + c.RequestID, Type: "give_item", Target: c.Text, Text: peer.ID, Notice: c.Notice}
				if validGood(c.Text) {
					a.Type, a.Target, a.Text = "give", peer.ID, c.Text
				}
				var given Event
				given, err = s.actAs(ctx, tx, r, a, true)
				if err == nil {
					p.record(given.Type, given.Text, given.Day, given.ID)
				}
				return err
			default:
				return invalid("未知来访操作。")
			}
		}
		if err != nil {
			return err
		}
	}
	if err = s.insertEvent(ctx, tx, &e, nil, at); err != nil {
		return err
	}
	p.record(c.Kind, e.Text, clock.Day, e.ID)
	return nil
}
