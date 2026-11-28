package world

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed bottles.sql
var bottleSchema string

type Bottle struct {
	ID      string       `json:"id"`
	Creator string       `json:"creator"`
	Phase   string       `json:"phase"`
	Place   string       `json:"place"`
	Holder  string       `json:"holder,omitempty"`
	Item    *Item        `json:"item,omitempty"`
	Notes   []BottleNote `json:"notes,omitempty"`
	Route   []string     `json:"route,omitempty"`
	Stops   []BottleStop `json:"stops,omitempty"`
	first   string
	tick    int64
}
type BottleStop struct {
	Name  string `json:"name"`
	Place string `json:"place"`
	Day   int64  `json:"day"`
	Verb  string `json:"verb"`
}
type BottleNote struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Name   string `json:"name"`
	Place  string `json:"place"`
	Day    int64  `json:"day"`
	State  string `json:"state"`
	Body   string `json:"body,omitempty"`
	Reason string `json:"reason,omitempty"`
}
type BottleBook struct {
	Nearby []Bottle `json:"nearby"`
	Mine   []Bottle `json:"mine"`
}

var river = []string{"spring", "shoal", "bend", "reeds", "mouth"}

func (s *Store) bottlePlace(place string, elapsed int64) string {
	i := slices.Index(river, place)
	if i < 0 {
		return place
	}
	for steps := max(int64(0), elapsed) / 4; steps > 0 && i+1 < len(river); steps-- {
		if !slices.Contains(s.rules.byID[place].Exits, river[i+1]) {
			break
		}
		i++
		place = river[i]
	}
	return place
}

const bottleSelect = `SELECT b.id,b.creator,b.phase,COALESCE(r.location_id,b.place),b.tick,b.holder,b.first_note,
 COALESCE(c.id,''),COALESCE(c.name,'') FROM bottles b LEFT JOIN residents r ON b.phase='held' AND r.id=b.holder
 LEFT JOIN bottle_cargo c ON c.bottle=b.id `

func (s *Store) scanBottle(row scanner, tick int64) (Bottle, error) {
	var b Bottle
	var item Item
	err := row.Scan(&b.ID, &b.Creator, &b.Phase, &b.Place, &b.tick, &b.Holder, &b.first, &item.ID, &item.Name)
	if b.Phase == "afloat" {
		b.Place = s.bottlePlace(b.Place, tick-b.tick)
	}
	if item.ID != "" {
		b.Item = &item
	}
	return b, err
}
func validateBottle(a Action) error {
	note := strings.TrimSpace(a.Text)
	validNote := note != "" && utf8.RuneCountInString(note) <= 120 && !strings.ContainsFunc(note, unicode.IsControl)
	switch a.Type {
	case "bottle_cast":
		if (a.Target == "" || identifierPattern.MatchString(a.Target)) && (a.Text == "" || validNote) && (a.Target != "" || validNote) {
			return nil
		}
	case "bottle_note", "bottle_revise":
		if identifierPattern.MatchString(a.Target) && validNote {
			return nil
		}
	case "bottle_swap":
		if identifierPattern.MatchString(a.Target) && identifierPattern.MatchString(a.Text) {
			return nil
		}
	case "bottle_pick", "bottle_release", "bottle_withdraw":
		if identifierPattern.MatchString(a.Target) && a.Text == "" {
			return nil
		}
	}
	return invalid("请检查瓶子、物件和字条。每张字条限 1 至 120 个可显示字符。")
}
func bottleEvent(ctx context.Context, tx *sql.Tx, s *Store, r Resident, at time.Time, kind, target, text, name string) (Event, error) {
	e := Event{Type: kind, ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID, Day: s.clockAt(at).Day, Target: target, Text: text, ItemName: name}
	err := s.insertEvent(ctx, tx, &e, nil, at)
	return e, err
}
func (s *Store) stopBottle(ctx context.Context, tx *sql.Tx, r Resident, bottle, verb, label string, at time.Time) (Event, error) {
	if _, err := tx.ExecContext(ctx, "INSERT INTO bottle_stops(bottle,actor,place,day,verb) VALUES(?,?,?,?,?)", bottle, r.ID, r.LocationID, s.clockAt(at).Day, verb); err != nil {
		return Event{}, err
	}
	return bottleEvent(ctx, tx, s, r, at, verb, bottle, label, "")
}

// Unique keepsakes live in exactly one of the ordinary inventory or bottle cargo tables.
// Both movements and their replay events commit in the same world transaction.
func (s *Store) exchange(ctx context.Context, tx *sql.Tx, r Resident, bottle, incoming string, at time.Time) error {
	var item Item
	err := tx.QueryRowContext(ctx, "DELETE FROM bottle_cargo WHERE bottle=? RETURNING id,name", bottle).Scan(&item.ID, &item.Name)
	if err == nil {
		if _, err = tx.ExecContext(ctx, "INSERT INTO items(id,name,owner_id) VALUES(?,?,?)", item.ID, item.Name, r.ID); err != nil {
			return err
		}
		if _, err = bottleEvent(ctx, tx, s, r, at, "bottle_unpack", item.ID, "从瓶中取回了"+item.Name+"。", item.Name); err != nil {
			return err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if incoming == "" {
		return nil
	}
	if incoming == item.ID {
		return invalid("请选择自己背包中的另一件物件。")
	}
	err = tx.QueryRowContext(ctx, "DELETE FROM items WHERE id=? AND owner_id=? RETURNING name", incoming, r.ID).Scan(&item.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("背包里没有这件独件物品。")
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO bottle_cargo VALUES(?,?,?)", bottle, incoming, item.Name); err != nil {
		return err
	}
	_, err = bottleEvent(ctx, tx, s, r, at, "bottle_pack", incoming, "把"+item.Name+"装进了瓶中。", item.Name)
	return err
}
func newNote(ctx context.Context, tx *sql.Tx, r Resident, bottle, body string, day int64) (string, error) {
	id := rand.Text()
	_, err := tx.ExecContext(ctx, "INSERT INTO bottle_notes(id,bottle,author,place,day,body) VALUES(?,?,?,?,?,?)", id, bottle, r.ID, r.LocationID, day, strings.TrimSpace(body))
	return id, err
}
func bottleDigest(a Action) [32]byte {
	raw, _ := json.Marshal(a)
	return sha256.Sum256(raw)
}
func previousBottleAction(ctx context.Context, tx *sql.Tx, r Resident, a Action) (Event, error) {
	var e Event
	var prior []byte
	var result string
	err := tx.QueryRowContext(ctx, "SELECT digest,result FROM bottle_receipts WHERE resident=? AND request=?", r.ID, a.RequestID).Scan(&prior, &result)
	if err != nil {
		return e, err
	}
	digest := bottleDigest(a)
	if !bytes.Equal(prior, digest[:]) {
		return e, conflict("请求编号已用于另一项行动。")
	}
	err = json.Unmarshal([]byte(result), &e)
	return e, err
}
func (s *Store) bottleAction(ctx context.Context, tx *sql.Tx, r Resident, a Action) (Event, error) {
	var err error
	var e Event
	digest := bottleDigest(a)
	at := s.now()
	clock := s.clockAt(at)
	e = Event{Type: a.Type, Day: clock.Day, ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID, At: at.UTC().Format(time.RFC3339Nano)}
	var b Bottle
	switch a.Type {
	case "bottle_cast":
		b.ID = rand.Text()
		phase := "afloat"
		if a.Text != "" {
			phase = "draft"
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO bottles(id,creator,phase,place,tick) VALUES(?,?,?,?,?)", b.ID, r.ID, phase, r.LocationID, clock.Tick); err != nil {
			return e, err
		}
		if a.Target != "" {
			if err = s.exchange(ctx, tx, r, b.ID, a.Target, at); err != nil {
				return e, err
			}
		}
		if a.Text != "" {
			id, err := newNote(ctx, tx, r, b.ID, a.Text, clock.Day)
			if err != nil {
				return e, err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE bottles SET first_note=? WHERE id=?", id, b.ID); err != nil {
				return e, err
			}
			e.Target, e.Text = b.ID, "已收好字条，审核通过后从这里放流。"
		} else {
			e, err = s.stopBottle(ctx, tx, r, b.ID, a.Type, "将一只漂流瓶放进河中。", at)
		}
	case "bottle_withdraw", "bottle_revise":
		var state, first, phase string
		err = tx.QueryRowContext(ctx, `SELECT n.bottle,n.state,b.first_note,b.phase FROM bottle_notes n JOIN bottles b ON b.id=n.bottle WHERE n.id=? AND n.author=?`, a.Target, r.ID).Scan(&b.ID, &state, &first, &phase)
		if errors.Is(err, sql.ErrNoRows) {
			return e, conflict("找不到自己的这张字条。")
		}
		if err != nil {
			return e, err
		}
		if !slices.Contains([]string{"queued", "review", "returned"}, state) {
			return e, conflict("这张字条已无法修改或撤回。")
		}
		if _, err = tx.ExecContext(ctx, "UPDATE bottle_notes SET state='withdrawn',dirty=1,reason='' WHERE id=?", a.Target); err != nil {
			return e, err
		}
		if a.Type == "bottle_revise" {
			// Preserve the place of writing when revising after leaving the shore.
			author := r
			if err = tx.QueryRowContext(ctx, "SELECT place FROM bottle_notes WHERE id=?", a.Target).Scan(&author.LocationID); err != nil {
				return e, err
			}
			id, err := newNote(ctx, tx, author, b.ID, a.Text, clock.Day)
			if err != nil {
				return e, err
			}
			if first == a.Target {
				if _, err = tx.ExecContext(ctx, "UPDATE bottles SET first_note=? WHERE id=?", id, b.ID); err != nil {
					return e, err
				}
			}
			e.Text = "已重新提交。"
		} else {
			if phase == "draft" && a.Target == first {
				if err = s.exchange(ctx, tx, r, b.ID, "", at); err != nil {
					return e, err
				}
				if _, err = tx.ExecContext(ctx, "UPDATE bottles SET phase='withdrawn' WHERE id=?", b.ID); err != nil {
					return e, err
				}
			}
			e.Text = "已撤回字条。"
		}
		e.Target = b.ID
	default:
		b, err = s.scanBottle(tx.QueryRowContext(ctx, bottleSelect+" WHERE b.id=?", a.Target), clock.Tick)
		if errors.Is(err, sql.ErrNoRows) {
			return e, conflict("未发现这只瓶子。")
		}
		if err != nil {
			return e, err
		}
		if a.Type == "bottle_pick" {
			if b.Phase != "afloat" || b.Place != r.LocationID {
				return e, conflict("这只瓶子现在不在你身边。")
			}
			_, err = tx.ExecContext(ctx, "UPDATE bottles SET phase='held',holder=?,place=?,tick=? WHERE id=?", r.ID, r.LocationID, clock.Tick, b.ID)
		} else if b.Phase != "held" || b.Holder != r.ID {
			return e, conflict("先在所在河岸捡起这只瓶子。")
		}
		if err != nil {
			return e, err
		}
		switch a.Type {
		case "bottle_pick":
			e, err = s.stopBottle(ctx, tx, r, b.ID, a.Type, "在岸边捡起了一只漂流瓶。", at)
		case "bottle_release":
			if _, err = tx.ExecContext(ctx, "UPDATE bottles SET phase='afloat',holder='',place=?,tick=? WHERE id=?", r.LocationID, clock.Tick, b.ID); err == nil {
				e, err = s.stopBottle(ctx, tx, r, b.ID, a.Type, "把漂流瓶放回了河里。", at)
			}
		case "bottle_swap":
			if err = s.exchange(ctx, tx, r, b.ID, a.Text, at); err == nil {
				e, err = s.stopBottle(ctx, tx, r, b.ID, a.Type, "换下了漂流瓶里的物件。", at)
			}
		case "bottle_note":
			_, err = newNote(ctx, tx, r, b.ID, a.Text, clock.Day)
			e.Target, e.Text = b.ID, "续写已提交，瓶子可以继续传递。"
		}
	}
	if err != nil {
		return e, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO bottle_visitors VALUES(?,?)", b.ID, r.ID); err != nil {
		return e, err
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO bottle_receipts VALUES(?,?,?,?)", r.ID, a.RequestID, digest[:], string(payload))
	return e, err
}
