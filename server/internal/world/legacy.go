package world

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func careChoices(ctx context.Context, tx *sql.Tx, o *Observation, clock Clock) error {
	var choices []LifeChoice
	if o.Survival.Bodies[0].Vital != nil {
		choices = append(choices, LifeChoice{Type: "vital_help", Kind: "vital", Label: "向身边的伙伴求救"}, LifeChoice{Type: "vital_wait", Kind: "vital", Label: "留在这里等一回合"})
	}
	for _, peer := range o.Nearby {
		b, err := loadBody(ctx, tx, peer.ID, clock.Tick)
		if err != nil {
			return err
		}
		var warned bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resident_fates WHERE resident=?)", peer.ID).Scan(&warned); err != nil {
			return err
		}
		if !warned && b.Thirst < 100 && b.Hunger < 100 {
			continue
		}
		if b.Thirst >= 90 {
			choices = append(choices, LifeChoice{Type: "vital_water", Kind: "vital", Target: peer.ID, Label: "扶" + peer.Name + "到河边喝水"})
		}
		for _, food := range []string{"berries", "meat"} {
			if b.Hunger >= 90 && o.Survival.Packs[0].Goods[food] > 0 {
				choices = append(choices, LifeChoice{Type: "vital_" + food, Kind: "vital", Target: peer.ID, Label: "喂" + peer.Name + "一份" + goodName(food)})
			}
		}
	}
	o.Life.Choices = append(choices, o.Life.Choices...)
	return nil
}

func settleEstate(ctx context.Context, tx *sql.Tx, r Resident, death Action) error {
	// Each item has exactly one custodian. Existing sealed gifts and bottles stay
	// in their own custody; only the ordinary inventory enters the estate.
	items, err := queryItems(ctx, tx, "owner_id=?", r.ID)
	if err != nil {
		return err
	}
	for _, item := range items {
		id := "estate-" + rand.Text()
		if _, err = tx.ExecContext(ctx, "INSERT INTO bequests VALUES(?,?,NULL,'',?,'ready')", id, r.ID, r.LocationID); err != nil {
			return err
		}
		if err = stashKeepsake(ctx, tx, r, death, id, item.ID, ""); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE bequests SET stage='ready',place=? WHERE author=? AND stage='sealed'", r.LocationID, r.ID); err != nil {
		return err
	}
	for _, q := range []string{
		"UPDATE bequests SET recipient=NULL WHERE recipient=?1 AND stage IN('ready','sealed')",
		"INSERT INTO estate_supplies SELECT resident_id,good,quantity FROM carried_goods WHERE resident_id=?1 AND quantity>0",
		"DELETE FROM carried_goods WHERE resident_id=?1",
	} {
		if _, err = tx.ExecContext(ctx, q, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func legacyAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	if a.Type == "legacy_words" {
		if a.Target != "" || !keepsakeText(a.Text, 220) {
			return invalid("请写下愿意收进公开生平的一句话，限 220 字。")
		}
		e.Text = strings.TrimSpace(a.Text)
		return nil
	}
	if a.Type == "legacy_seal" {
		heir, item, ok := strings.Cut(a.Target, "/")
		if !ok || !identifierPattern.MatchString(item) || (a.Text != "" && !keepsakeText(a.Text, 220)) {
			return invalid("请选择信物、收件人，并留下至多 220 字。")
		}
		var met bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM river_contacts c JOIN living_residents h ON h.id=?2
			WHERE c.first=min(?1,?2) AND c.second=max(?1,?2))`, r.ID, heir).Scan(&met); err != nil {
			return err
		}
		if !met {
			return conflict("只能托付给亲自见过且在世的居民。")
		}
		id := "estate-" + rand.Text()
		if _, err := tx.ExecContext(ctx, "INSERT INTO bequests VALUES(?,?,?,?,?,'sealed')", id, r.ID, heir, strings.TrimSpace(a.Text), r.LocationID); err != nil {
			return err
		}
		e.Target, e.Text = id, "封存了一件身后托付的信物。"
		return stashKeepsake(ctx, tx, r, a, id, item, "")
	}
	if a.Text != "" {
		return invalid("这项行动只需要选择目标。")
	}
	if a.Type == "legacy_supply" {
		author, good, ok := strings.Cut(a.Target, "/")
		if !ok || !validGood(good) {
			return invalid("请选择遗物包中的物资。")
		}
		var units int
		err := tx.QueryRowContext(ctx, `SELECT s.units FROM estate_supplies s JOIN residents d ON d.id=s.author
			WHERE s.author=? AND s.good=? AND d.location_id=?`, author, good, r.LocationID).Scan(&units)
		if err != nil {
			return keepsakeMissing(err, "这份遗物已经被领取或不在此地。")
		}
		if units == 1 {
			_, err = tx.ExecContext(ctx, "DELETE FROM estate_supplies WHERE author=? AND good=?", author, good)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE estate_supplies SET units=units-1 WHERE author=? AND good=?", author, good)
		}
		if err != nil {
			return err
		}
		e.Text = "从遗物包里领走一份" + goodName(good) + "。"
		return changeGoods(ctx, tx, r.ID, good, 1)
	}
	var author, heir, place, stage, itemName string
	err := tx.QueryRowContext(ctx, `SELECT b.author,COALESCE(b.recipient,''),b.place,b.stage,c.name FROM bequests b JOIN keepsake_cargo c ON c.package=b.id WHERE b.id=?`, a.Target).Scan(&author, &heir, &place, &stage, &itemName)
	if err != nil {
		return keepsakeMissing(err, "找不到这份托付。")
	}
	switch a.Type {
	case "legacy_recall":
		if stage != "sealed" || r.ID != author {
			return conflict("只有托付人能取回封存的物件。")
		}
		stage = "recalled"
		e.Text = "取回了先前封存的「" + itemName + "」。"
	case "legacy_claim":
		if stage != "ready" || place != r.LocationID || (heir != "" && heir != r.ID) {
			return conflict("须由合适的收件人亲自到遗物所在河段领取。")
		}
		stage = "claimed"
		e.Text = "亲手领到了遗物「" + itemName + "」。"
	case "legacy_decline":
		if stage != "ready" || heir != r.ID {
			return conflict("只能谢绝留给自己的遗物。")
		}
		e.Text = "将托付的信物留给日后经过这段河岸的人。"
		_, err = tx.ExecContext(ctx, "UPDATE bequests SET recipient=NULL WHERE id=?", a.Target)
		return err
	default:
		return invalid("未知的传承行动。")
	}
	if err = claimKeepsakes(ctx, tx, r, a); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE bequests SET stage=? WHERE id=?", stage, a.Target)
	return err
}

func legacyView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	if r == nil {
		return nil
	}
	peers, err := knownResidents(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	items, err := queryItems(ctx, tx, "owner_id=?", r.ID)
	if err != nil {
		return err
	}
	for _, item := range items {
		for _, peer := range peers {
			v.Choices = append(v.Choices, LifeChoice{Type: "legacy_seal", Target: peer.ID + "/" + item.ID, Label: "将「" + item.Name + "」托付给" + peer.Name, Prompt: "写给收件人的话（可选）", OptionalText: true, Example: "愿它陪你走过下游。"})
		}
	}
	v.Choices = append(v.Choices, LifeChoice{Type: "legacy_words", Label: "给生平留一句话", Prompt: "愿意公开留存的话", Example: "我最记得我们初次见面的那段河岸。"})
	rows, err := tx.QueryContext(ctx, `SELECT b.id,b.stage,b.author,COALESCE(b.recipient,''),b.place,b.note,c.name,a.name,location.name FROM bequests b
		JOIN keepsake_cargo c ON c.package=b.id JOIN residents a ON a.id=b.author JOIN locations location ON location.id=b.place
		WHERE (b.author=?1 AND b.stage='sealed') OR (b.stage='ready' AND (b.recipient=?1 OR (b.place=?2 AND b.recipient IS NULL)))
		OR (b.stage='claimed' AND b.recipient=?1) ORDER BY b.rowid DESC`, r.ID, r.LocationID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, stage, author, heir, place, note, item, name, bank string
		if err = rows.Scan(&id, &stage, &author, &heir, &place, &note, &item, &name, &bank); err != nil {
			return err
		}
		entry := LifeEntry{ID: id, Kind: "legacy", Title: name + "的" + item, Actor: author, Place: place, Text: "保存在" + bank + "。"}
		if stage == "ready" && heir == r.ID {
			entry.Kind = "inheritance"
			entry.Text = "请到" + bank + "领取。"
		}
		if stage == "claimed" {
			entry.Text = "已在" + bank + "领取。"
		}
		if heir == r.ID || author == r.ID {
			entry.Text += " " + note
		}
		v.Entries = append(v.Entries, entry)
		if stage == "sealed" {
			v.Choices = append(v.Choices, LifeChoice{Type: "legacy_recall", Target: id, Label: "取回托付的" + item})
			continue
		}
		if stage != "ready" {
			continue
		}
		if place == r.LocationID {
			v.Choices = append(v.Choices, LifeChoice{Type: "legacy_claim", Target: id, Label: "领取" + name + "留下的" + item})
		}
		if heir == r.ID {
			v.Choices = append(v.Choices, LifeChoice{Type: "legacy_decline", Target: id, Label: "谢绝" + name + "留下的" + item})
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	supplies, err := tx.QueryContext(ctx, `SELECT s.author,d.name,s.good,s.units FROM estate_supplies s JOIN residents d ON d.id=s.author WHERE d.location_id=? ORDER BY d.id,s.good`, r.LocationID)
	if err != nil {
		return err
	}
	defer supplies.Close()
	for supplies.Next() {
		var id, name, good string
		var n int
		if err = supplies.Scan(&id, &name, &good, &n); err != nil {
			return err
		}
		v.Choices = append(v.Choices, LifeChoice{Type: "legacy_supply", Target: id + "/" + good, Label: fmt.Sprintf("从%s的遗物包取一份%s（余 %d）", name, goodName(good), n)})
	}
	return supplies.Err()
}

type FirstMeeting struct {
	Name    string `json:"name"`
	EventID int64  `json:"event_id"`
	Day     int64  `json:"day"`
}
type Biography struct {
	Meeting  *FirstMeeting `json:"meeting,omitempty"`
	Resident Resident      `json:"resident"`
	Birth    Event         `json:"birth"`
	Death    *Event        `json:"death,omitempty"`
	Events   []Event       `json:"events"`
	Items    []Item        `json:"items"`
}

func (s *Store) Biography(ctx context.Context, id string) (Biography, error) {
	var b Biography
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return b, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, "SELECT id,name,location_id FROM residents WHERE id=?", id).Scan(&b.Resident.ID, &b.Resident.Name, &b.Resident.LocationID)
	if errors.Is(err, sql.ErrNoRows) {
		return b, &InputError{"not_found", "找不到这位居民。"}
	}
	if err != nil {
		return b, err
	}
	b.Birth, err = scanEvent(tx.QueryRowContext(ctx, eventSelect+" WHERE e.kind='join' AND e.actor_id=? ORDER BY e.id LIMIT 1", id))
	if err != nil {
		return b, err
	}
	death, err := scanEvent(tx.QueryRowContext(ctx, eventSelect+" JOIN resident_fates f ON f.death=e.id WHERE f.resident=?", id))
	if err == nil {
		b.Death = &death
	} else if !errors.Is(err, sql.ErrNoRows) {
		return b, err
	}
	b.Events, err = residentHighlights(ctx, tx, id, 100)
	if err != nil {
		return b, err
	}
	var meeting FirstMeeting
	err = tx.QueryRowContext(ctx, `SELECT peer.name,c.encounter,d.day FROM river_contacts c JOIN residents peer ON peer.id=CASE WHEN c.first=?1 THEN c.second ELSE c.first END
		JOIN survival_events d ON d.event_id=c.encounter WHERE ?1 IN(c.first,c.second) ORDER BY c.encounter,peer.id LIMIT 1`, id).Scan(&meeting.Name, &meeting.EventID, &meeting.Day)
	if err == nil {
		b.Meeting = &meeting
	} else if !errors.Is(err, sql.ErrNoRows) {
		return b, err
	}
	b.Items = []Item{}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.name FROM work_pieces p WHERE maker=?1 UNION SELECT c.item,c.name FROM bequests b JOIN keepsake_cargo c ON c.package=b.id WHERE b.author=?1 AND b.stage IN('ready','claimed') ORDER BY 2`, id)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Item
		if err = rows.Scan(&item.ID, &item.Name); err != nil {
			return b, err
		}
		b.Items = append(b.Items, item)
	}
	return b, rows.Err()
}

func residentHighlights(ctx context.Context, tx *sql.Tx, id string, limit int) ([]Event, error) {
	return queryEvents(ctx, tx, ` WHERE e.id IN(
		SELECT min(encounter) FROM river_contacts WHERE ?1 IN(first,second)
		UNION SELECT id FROM events WHERE actor_id=?1 AND kind IN('legacy_words','work_make','work_teach','work_reproduce','vital_recovered','legacy_claim','vital_death','give_item','visit_open')
		UNION SELECT id FROM events WHERE actor_id=?1 AND kind IN('vital_berries','vital_meat','vital_water')
		UNION SELECT id FROM events WHERE target=?1 AND kind IN('vital_water','vital_berries','vital_meat')
		UNION SELECT e.id FROM events e JOIN work_lessons l ON l.id=e.target WHERE e.kind='work_teach' AND l.learner=?1
		UNION SELECT e.id FROM events e JOIN survival_events d ON d.event_id=e.id JOIN work_lessons l ON l.id=d.request_target WHERE e.kind='work_reproduce' AND l.teacher=?1
		UNION SELECT e.id FROM events e JOIN bequests b ON b.id=e.target WHERE e.kind='legacy_claim' AND b.author=?1
		) ORDER BY e.id DESC LIMIT ?2`, id, limit)
}
