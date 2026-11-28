package world

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func keepsakeView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	var inventory []Item
	var peers []Resident
	var err error
	if r != nil {
		inventory, err = queryItems(ctx, tx, "owner_id=?", r.ID)
		if err != nil {
			return err
		}
		peers, err = queryResidents(ctx, tx, "WHERE location_id=? AND id<>?", r.LocationID, r.ID)
		if err != nil {
			return err
		}
		if len(peers) > 12 {
			peers = peers[:12]
		}
		if len(inventory) > 12 {
			inventory = inventory[:12]
		}
		for _, peer := range peers {
			v.Choices = append(v.Choices, LifeChoice{Type: "gift_prepare", Target: peer.ID, Label: "为" + peer.Name + "准备惊喜", Prompt: "写一张等拆礼物时再读的卡片", Example: "上次在河边遇见你，我就想给你带点什么。"})
		}
		for _, item := range inventory {
			v.Choices = append(v.Choices,
				LifeChoice{Type: "riddle_hide", Target: item.ID, Label: "把" + item.Name + "藏成谜题", Prompt: "谜名｜谜底；藏好后亲自沿路留刻痕", Example: "水边的旧朋友｜河蚌"},
				LifeChoice{Type: "letter_seal", Target: item.ID, Label: "把" + item.Name + "留给未来", Prompt: "等待天数｜收件人到期能读的线索｜解读后才公开的原意", Example: "100｜我曾在这片水边找到它。｜那天有个朋友陪我等雨停。"})
		}
	}
	if err = giftView(ctx, tx, r, inventory, peers, v); err != nil {
		return err
	}
	if err = riddleView(ctx, tx, r, v); err != nil {
		return err
	}
	if r != nil {
		if err = riddleCorrespondence(ctx, tx, *r, v); err != nil {
			return err
		}
	}
	return letterView(ctx, tx, r, day, v)
}

// A reply may reach the author while the trail is still open. Keep its body
// out of both the public timeline and other seekers' views.
func riddleCorrespondence(ctx context.Context, tx *sql.Tx, r Resident, v *LifeView) error {
	available, err := tx.QueryContext(ctx, `SELECT b.id,b.title FROM riddle_trails t
		JOIN bank_riddles b ON b.id=t.riddle LEFT JOIN riddle_replies m ON m.riddle=t.riddle AND m.seeker=t.seeker
		WHERE t.seeker=? AND m.id IS NULL ORDER BY t.rowid DESC LIMIT 24`, r.ID)
	if err != nil {
		return err
	}
	defer available.Close()
	for available.Next() {
		var id, title string
		if err = available.Scan(&id, &title); err != nil {
			return err
		}
		v.Choices = append(v.Choices, LifeChoice{Type: "riddle_reply", Target: id, Label: "给「" + title + "」的出题人留信",
			Prompt: "写下沿途的意外发现或你对这道谜的想法", Example: "读到你留下的刻痕时，我想知道以前是否也有人走过这条路。"})
	}
	if err = available.Err(); err != nil {
		return err
	}
	mail, err := tx.QueryContext(ctx, `SELECT m.id,b.id,b.title,m.seeker,r.name,m.place,m.day,m.body
		FROM riddle_replies m JOIN bank_riddles b ON b.id=m.riddle JOIN residents r ON r.id=m.seeker
		WHERE b.author=?1 OR m.seeker=?1 ORDER BY m.rowid DESC LIMIT 24`, r.ID)
	if err != nil {
		return err
	}
	defer mail.Close()
	for mail.Next() {
		var title, name string
		entry := LifeEntry{Kind: "riddle"}
		if err = mail.Scan(&entry.ID, &entry.Parent, &title, &entry.Actor, &name, &entry.Place, &entry.Day, &entry.Text); err != nil {
			return err
		}
		entry.Title = name + "给「" + title + "」的回信"
		v.Entries = append(v.Entries, entry)
	}
	return mail.Err()
}

type giftPart struct {
	item, name, giver, giverName, story string
	told                                bool
}

func giftParts(ctx context.Context, tx *sql.Tx, id string) ([]giftPart, error) {
	rows, err := tx.QueryContext(ctx, `SELECT c.item,c.name,c.giver,r.name,c.story,s.contributor IS NOT NULL FROM keepsake_cargo c
		JOIN residents r ON r.id=c.giver LEFT JOIN gift_stories s ON s.gift=c.package AND s.contributor=c.giver
		WHERE c.package=? ORDER BY c.rowid`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var parts []giftPart
	for rows.Next() {
		var p giftPart
		if err = rows.Scan(&p.item, &p.name, &p.giver, &p.giverName, &p.story, &p.told); err != nil {
			return nil, err
		}
		parts = append(parts, p)
	}
	return parts, rows.Err()
}

func giftView(ctx context.Context, tx *sql.Tx, r *Resident, items []Item, peers []Resident, v *LifeView) error {
	where := "g.stage='opened'"
	var args []any
	if r != nil {
		where = `g.host=?1 OR EXISTS(SELECT 1 FROM gift_helpers h WHERE h.gift=g.id AND h.resident=?1 AND (h.status='joined' OR (h.status='invited' AND g.stage='preparing')))
			OR (g.recipient=?1 AND (g.stage='opened' OR (g.stage='wrapped' AND g.place=?2)))`
		args = []any{r.ID, r.LocationID}
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+giftFields+" FROM surprise_gifts g WHERE "+where+" ORDER BY (g.stage='opened'),g.rowid DESC LIMIT 24", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var g surpriseGift
		if err = g.scan(rows); err != nil {
			return err
		}
		entry := LifeEntry{Kind: "gift", ID: g.id, Title: "一份河岸惊喜", Place: g.place, Day: g.day}
		if r == nil {
			entry.Actor = g.recipient
			var recipient string
			var count int
			if err = tx.QueryRowContext(ctx, `SELECT r.name,(SELECT count(*) FROM keepsake_cargo WHERE package=?) FROM residents r WHERE r.id=?`, g.id, g.recipient).Scan(&recipient, &count); err != nil {
				return err
			}
			entry.Title = recipient + "拆开了礼物"
			entry.Text = fmt.Sprintf("拆开包裹，在河岸收下了 %d 件东西。", count)
			v.Entries = append(v.Entries, entry)
			continue
		}
		if err = giftPersonalView(ctx, tx, *r, g, items, peers, v, &entry); err != nil {
			return err
		}
		v.Entries = append(v.Entries, entry)
	}
	return rows.Err()
}

func giftPersonalView(ctx context.Context, tx *sql.Tx, r Resident, g surpriseGift, items []Item, peers []Resident, v *LifeView, entry *LifeEntry) error {
	var recipient, host string
	err := tx.QueryRowContext(ctx, `SELECT a.name,b.name FROM residents a,residents b WHERE a.id=? AND b.id=?`, g.recipient, g.host).Scan(&recipient, &host)
	if err != nil {
		return err
	}
	if g.recipient == r.ID && g.stage == "wrapped" {
		entry.Title, entry.Text = "一份给你的包裹", "包裹上写着你的名字，结还系着。"
		v.Choices = append(v.Choices, LifeChoice{Type: "gift_open", Target: g.id, Label: "亲手拆开包裹"})
		return nil
	}

	if g.recipient != r.ID {
		entry.Title, entry.Actor = "给"+recipient+"的惊喜", g.host
	}
	if g.stage == "preparing" && r.ID != g.host {
		var status string
		if err = tx.QueryRowContext(ctx, "SELECT status FROM gift_helpers WHERE gift=? AND resident=?", g.id, r.ID).Scan(&status); err != nil {
			return err
		}
		if status == "invited" {
			entry.Text = host + "邀你一起准备一份礼物。"
			v.Choices = append(v.Choices, LifeChoice{Type: "gift_join", Target: g.id, Label: "答应一起准备礼物"}, LifeChoice{Type: "gift_decline", Target: g.id, Label: "婉拒这次邀请"})
			return nil
		}
	}
	parts, err := giftParts(ctx, tx, g.id)
	if err != nil {
		return err
	}
	switch g.stage {
	case "opened":
		entry.Text = "卡片上写着「" + g.note + "」。"
		here := map[string]bool{}
		for _, p := range peers {
			here[p.ID] = true
		}
		for _, p := range parts {
			entry.Text += " " + p.name + "。"
			if p.told || r.ID != g.recipient {
				entry.Text += "来自" + p.giverName + "。" + p.story
			} else if here[p.giver] {
				v.Choices = append(v.Choices, LifeChoice{Type: "gift_story", Target: g.id, Label: "向" + p.giverName + "打听礼物的来历", Prompt: "打听对象的居民编号", Example: p.giver})
				delete(here, p.giver)
			}
		}
	case "wrapped":
		entry.Text = "礼物已包好，等" + recipient + "来到河岸。"
	case "preparing":
		entry.Text = "卡片「" + g.note + "」。"
		for _, p := range parts {
			entry.Text += " " + p.giverName + "放入了" + p.name + "。"
		}
		if r.LocationID == g.place {
			if len(parts) < 12 {
				for _, item := range items {
					v.Choices = append(v.Choices, LifeChoice{Type: "gift_add", Target: g.id, Label: "把" + item.Name + "放进礼物", Prompt: "物件编号｜想在重逢时告诉对方的来历", Example: item.ID + "｜这是我在河岸亲手找到的。"})
				}
			}
			if len(parts) > 0 && r.ID == g.host {
				v.Choices = append(v.Choices, LifeChoice{Type: "gift_wrap", Target: g.id, Label: "包好礼物，等收礼人来拆"})
			}
		}
		if r.ID == g.host {
			helpers, err := tx.QueryContext(ctx, "SELECT resident FROM gift_helpers WHERE gift=?", g.id)
			if err != nil {
				return err
			}
			defer helpers.Close()
			excluded := map[string]bool{g.recipient: true}
			for helpers.Next() {
				var id string
				if err = helpers.Scan(&id); err != nil {
					return err
				}
				excluded[id] = true
			}
			if err = helpers.Err(); err != nil {
				return err
			}
			for _, peer := range peers {
				if !excluded[peer.ID] {
					v.Choices = append(v.Choices, LifeChoice{Type: "gift_invite", Target: g.id, Label: "悄悄请" + peer.Name + "帮忙", Prompt: "受邀居民编号", Example: peer.ID})
				}
			}
		}
	}
	return nil
}

type riddleMark struct{ place, placeName, clue string }

func riddleView(ctx context.Context, tx *sql.Tx, r *Resident, v *LifeView) error {
	where := "b.stage IN ('open','solved')"
	var args []any
	if r != nil {
		where = `b.author=?1 OR b.finder=?1 OR EXISTS(SELECT 1 FROM riddle_trails t WHERE t.riddle=b.id AND t.seeker=?1)
			OR (b.stage='open' AND ?2=(SELECT place FROM riddle_marks WHERE riddle=b.id ORDER BY step DESC LIMIT 1))`
		args = []any{r.ID, r.LocationID}
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+riddleFields+" FROM bank_riddles b WHERE "+where+" ORDER BY (b.stage='solved'),b.rowid DESC LIMIT 24", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b bankRiddle
		if err = b.scan(rows); err != nil {
			return err
		}
		entry := LifeEntry{Kind: "riddle", ID: b.id, Title: b.title, Actor: b.author, Day: b.day}
		switch {
		case b.stage == "solved":
			var finder, item string
			if err = tx.QueryRowContext(ctx, `SELECT r.name,c.name FROM residents r,keepsake_cargo c WHERE r.id=? AND c.package=?`, b.finder, b.id).Scan(&finder, &item); err != nil {
				return err
			}
			entry.Place = b.place
			entry.Text = finder + "寻到了" + item + "，谜底是「" + b.answer + "」。"
		case r == nil:
			entry.Text = "一道正在河岸等候后来者的藏宝谜。"
		default:
			if err = riddlePersonalView(ctx, tx, *r, b, v, &entry); err != nil {
				return err
			}
		}
		v.Entries = append(v.Entries, entry)
	}
	return rows.Err()
}

func riddlePersonalView(ctx context.Context, tx *sql.Tx, r Resident, b bankRiddle, v *LifeView, entry *LifeEntry) error {
	rows, err := tx.QueryContext(ctx, `SELECT m.place,l.name,m.clue FROM riddle_marks m JOIN locations l ON l.id=m.place WHERE m.riddle=? ORDER BY m.step`, b.id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var marks []riddleMark
	for rows.Next() {
		var m riddleMark
		if err = rows.Scan(&m.place, &m.placeName, &m.clue); err != nil {
			return err
		}
		marks = append(marks, m)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if b.author == r.ID {
		entry.Place, entry.Text = b.place, "你埋下的谜底是「"+b.answer+"」。"
		prev := b.place
		var previousName string
		if err = tx.QueryRowContext(ctx, "SELECT name FROM locations WHERE id=?", b.place).Scan(&previousName); err != nil {
			return err
		}
		for _, m := range marks {
			entry.Text += " " + m.placeName + "的刻痕「" + m.clue + "」。"
			prev, previousName = m.place, m.placeName
		}
		if b.stage == "draft" {
			if len(marks) < 6 && prev != r.LocationID {
				clue := "去" + previousName + "找更早的一枚刻痕。"
				if len(marks) == 0 {
					clue = "回到" + previousName + "。谜底藏在这句话里：「" + b.answer + "」。"
				}
				v.Choices = append(v.Choices, LifeChoice{Type: "riddle_mark", Target: b.id, Label: "在脚下刻一枚寻宝线索", Prompt: "为走到这里的人指出上一站或谜底", Example: clue})
			}
			if len(marks) > 0 {
				v.Choices = append(v.Choices, LifeChoice{Type: "riddle_publish", Target: b.id, Label: "把藏宝谜留给河岸上的人"})
			} else {
				entry.Text += " 到另一个河段留下第一枚线索。"
			}
		}
		return nil
	}
	next := len(marks)
	err = tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT last_step-1 FROM riddle_trails WHERE riddle=? AND seeker=?),?)", b.id, r.ID, next).Scan(&next)
	if err != nil {
		return err
	}
	var clues []string
	for i := len(marks) - 1; i >= next; i-- {
		m := marks[i]
		clues = append(clues, m.placeName+"「"+m.clue+"」")
	}
	entry.Text = strings.Join(clues, "；")
	if next > 0 && marks[next-1].place == r.LocationID {
		entry.Place = r.LocationID
		entry.Text += " 脚边有一枚尚未读过的刻痕。"
		v.Choices = append(v.Choices, LifeChoice{Type: "riddle_read", Target: b.id, Label: "俯身读一枚刻痕"})
	} else if next == 0 && b.place == r.LocationID {
		entry.Place = r.LocationID
		v.Choices = append(v.Choices, LifeChoice{Type: "riddle_solve", Target: b.id, Label: "报出谜底，取走宝物", Prompt: "从亲自读到的刻痕中推测谜底", Example: "填写从刻痕推测的答案"})
	}
	return nil
}

func letterView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	where := "f.reader IS NOT NULL"
	var args []any
	if r != nil {
		where = `f.author=? OR f.reader=? OR (f.place=? AND f.opens<=?)`
		args = []any{r.ID, r.ID, r.LocationID, day}
	}
	rows, err := tx.QueryContext(ctx, `SELECT f.id,f.author,f.place,f.day,f.opens,f.inscription,f.intention,
		COALESCE(f.reader,''),COALESCE(rr.name,''),f.interpretation,c.name,ra.name
		FROM future_letters f JOIN keepsake_cargo c ON c.package=f.id JOIN residents ra ON ra.id=f.author
		LEFT JOIN residents rr ON rr.id=f.reader WHERE `+where+" ORDER BY (f.reader IS NOT NULL),f.rowid DESC LIMIT 24", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		entry := LifeEntry{Kind: "letter", Title: "给未来的信"}
		var opens int64
		var inscription, intention, reader, readerName, interpretation, item, authorName string
		if err = rows.Scan(&entry.ID, &entry.Actor, &entry.Place, &entry.Day, &opens, &inscription, &intention, &reader, &readerName, &interpretation, &item, &authorName); err != nil {
			return err
		}
		entry.Text = fmt.Sprintf("第 %d 天启封。%s留下了%s，附言「%s」。", opens, authorName, item, inscription)
		switch {
		case reader != "":
			entry.Text += readerName + "的解读「" + interpretation + "」。作者的本意「" + intention + "」。"
		case r != nil && r.ID == entry.Actor:
			entry.Text += "你封存的本意「" + intention + "」。"
		case r != nil:
			v.Choices = append(v.Choices, LifeChoice{Type: "letter_interpret", Target: entry.ID, Label: "写下解读，启封原文", Prompt: "根据眼前的信物、署名与线索写出你的理解", Example: "也许这件" + item + "让写信人想起了一个相约在此的朋友。"})
		}
		v.Entries = append(v.Entries, entry)
	}
	return rows.Err()
}
