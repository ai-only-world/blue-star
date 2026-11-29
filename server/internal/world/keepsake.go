package world

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed keepsake.sql
var keepsakeSchema string

func keepsakeAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	// target and text can contain a recipient, the hidden item or the answer.
	// Put only an opaque package ID and a deliberately public account in the event.
	e.Target = ""
	switch a.Type {
	case "gift_prepare", "gift_invite", "gift_join", "gift_decline", "gift_add", "gift_wrap", "gift_open", "gift_story":
		return giftAction(ctx, tx, r, a, e)
	case "riddle_hide", "riddle_mark", "riddle_publish", "riddle_read", "riddle_solve", "riddle_reply":
		return riddleAction(ctx, tx, r, a, e)
	case "letter_seal", "letter_interpret":
		return letterAction(ctx, tx, r, a, e)
	default:
		return invalid("未知的留藏行动。")
	}
}

func keepsakeText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max && !strings.ContainsFunc(s, unicode.IsControl)
}

func keepsakeParts(s string, n int) []string {
	parts := strings.SplitN(strings.ReplaceAll(s, "｜", "|"), "|", n)
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func keepsakeMissing(err error, message string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return conflict(message)
	}
	return err
}

func stashKeepsake(ctx context.Context, tx *sql.Tx, r Resident, a Action, pack, item, story string) error {
	var name string
	err := tx.QueryRowContext(ctx, "DELETE FROM items WHERE id=? AND owner_id=? RETURNING name", item, r.ID).Scan(&name)
	if err != nil {
		return keepsakeMissing(err, "背包里没有这件物品。")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO keepsake_cargo(package,item,name,giver,story) VALUES(?,?,?,?,?)",
		pack, item, name, r.ID, story); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO keepsake_item_moves(actor,request_id,item,name) VALUES(?,?,?,?)", r.ID, a.RequestID, item, name)
	return err
}

func claimKeepsakes(ctx context.Context, tx *sql.Tx, r Resident, a Action) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO items(id,name,owner_id)
		SELECT item,name,? FROM keepsake_cargo WHERE package=? AND claimed=0`, r.ID, a.Target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO keepsake_item_moves(actor,request_id,item,name,owner)
		SELECT ?,?,item,name,? FROM keepsake_cargo WHERE package=? AND claimed=0`, r.ID, a.RequestID, r.ID, a.Target); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE keepsake_cargo SET claimed=1 WHERE package=? AND claimed=0", a.Target)
	return err
}

func keepsakeNeighbor(ctx context.Context, tx *sql.Tx, r Resident, target string) error {
	if !identifierPattern.MatchString(target) || target == r.ID {
		return invalid("请选择身边另一位居民。")
	}
	var present bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM living_residents WHERE id=? AND location_id=?)", target, r.LocationID).Scan(&present)
	if err == nil && !present {
		return conflict("这位居民不在身边。")
	}
	return err
}

type surpriseGift struct {
	id, host, recipient, place, note, stage string
	day                                     int64
}

const giftFields = "g.id,g.host,g.recipient,g.place,g.note,g.stage,g.day"

func (g *surpriseGift) scan(row scanner) error {
	return row.Scan(&g.id, &g.host, &g.recipient, &g.place, &g.note, &g.stage, &g.day)
}

func giftAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	if a.Type == "gift_prepare" {
		if !keepsakeText(a.Text, 220) {
			return invalid("请写一张 1 至 220 字的礼物卡。")
		}
		if err := keepsakeNeighbor(ctx, tx, r, a.Target); err != nil {
			return err
		}
		e.Target, e.Text = "gift-"+rand.Text(), "在河岸准备了一张礼物卡。"
		_, err := tx.ExecContext(ctx, `INSERT INTO surprise_gifts(id,host,recipient,place,day,note) VALUES(?,?,?,?,?,?)`,
			e.Target, r.ID, a.Target, r.LocationID, e.Day, strings.TrimSpace(a.Text))
		return err
	}
	var g surpriseGift
	if err := g.scan(tx.QueryRowContext(ctx, "SELECT "+giftFields+" FROM surprise_gifts g WHERE g.id=?", a.Target)); err != nil {
		return keepsakeMissing(err, "没有这份待办的礼物。")
	}
	e.Target = g.id
	var helper string
	err := tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT status FROM gift_helpers WHERE gift=? AND resident=?),'')", g.id, r.ID).Scan(&helper)
	if err != nil {
		return err
	}
	switch a.Type {
	case "gift_invite":
		if r.ID != g.host || g.stage != "preparing" || a.Text == g.recipient {
			return conflict("只有发起者可以邀请帮手，收礼人需要保密。")
		}
		if err = keepsakeNeighbor(ctx, tx, r, a.Text); err != nil {
			return err
		}
		e.Text = "悄悄邀请了一个帮手。"
		var invited string
		err = tx.QueryRowContext(ctx, `INSERT INTO gift_helpers(gift,resident) VALUES(?,?)
			ON CONFLICT DO NOTHING RETURNING resident`, g.id, a.Text).Scan(&invited)
		return keepsakeMissing(err, "已经邀请过这位居民。")
	case "gift_join", "gift_decline":
		if g.stage != "preparing" || helper != "invited" || a.Text != "" {
			return conflict("没有可回应的礼物邀请。")
		}
		status := "joined"
		e.Text = "答应一起准备礼物。"
		if a.Type == "gift_decline" {
			status, e.Text = "declined", "婉拒了一份邀请。"
		}
		_, err = tx.ExecContext(ctx, "UPDATE gift_helpers SET status=? WHERE gift=? AND resident=?", status, g.id, r.ID)
	case "gift_add":
		if g.stage != "preparing" || r.LocationID != g.place || (g.host != r.ID && helper != "joined") {
			return conflict("只有筹备人在礼物所在的河段才能放进物件。")
		}
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM keepsake_cargo WHERE package=?", g.id).Scan(&count); err != nil {
			return err
		}
		if count >= 12 {
			return conflict("这份礼物里已放入十二件物品，可以包装了。")
		}
		parts := keepsakeParts(a.Text, 2)
		if !identifierPattern.MatchString(parts[0]) || (len(parts) == 2 && !keepsakeText(parts[1], 160)) {
			return invalid("填写物件编号，可在竖线后写一段来历。")
		}
		story := ""
		if len(parts) == 2 {
			story = parts[1]
		}
		e.Text = "收好了一件准备中的礼物。"
		return stashKeepsake(ctx, tx, r, a, g.id, parts[0], story)
	case "gift_wrap":
		if r.ID != g.host || r.LocationID != g.place || g.stage != "preparing" || a.Text != "" {
			return conflict("发起者须回到礼物旁包装。")
		}
		e.Text = "系好了包裹的结。"
		var id string
		err = tx.QueryRowContext(ctx, `UPDATE surprise_gifts SET stage='wrapped' WHERE id=?
			AND EXISTS(SELECT 1 FROM keepsake_cargo WHERE package=?) RETURNING id`, g.id, g.id).Scan(&id)
		return keepsakeMissing(err, "礼物盒还是空的。")
	case "gift_open":
		if r.ID != g.recipient || r.LocationID != g.place || g.stage != "wrapped" || a.Text != "" {
			return conflict("收礼人要亲自来到包裹旁拆礼物。")
		}
		if err = claimKeepsakes(ctx, tx, r, a); err != nil {
			return err
		}
		e.Text = "打开了为自己准备的惊喜，把礼物收进了背包。"
		_, err = tx.ExecContext(ctx, "UPDATE surprise_gifts SET stage='opened' WHERE id=?", g.id)
	case "gift_story":
		if g.stage != "opened" || r.ID != g.recipient {
			return conflict("拆开礼物后，可以去寻找它的来历。")
		}
		if err = keepsakeNeighbor(ctx, tx, r, a.Text); err != nil {
			return err
		}
		var contributor string
		err = tx.QueryRowContext(ctx, `INSERT INTO gift_stories(gift,contributor)
			SELECT ?,? WHERE EXISTS(SELECT 1 FROM keepsake_cargo WHERE package=? AND giver=?)
			ON CONFLICT DO NOTHING RETURNING contributor`, g.id, a.Text, g.id, a.Text).Scan(&contributor)
		e.Text = "在重逢时听到了礼物的一段来历。"
		return keepsakeMissing(err, "这位居民没有新的来历可以讲。")
	default:
		return invalid("没有这种惊喜行动。")
	}
	return err
}

type bankRiddle struct {
	id, author, place, title, answer, stage, finder string
	day                                             int64
}

const riddleFields = "b.id,b.author,b.place,b.title,b.answer,b.stage,COALESCE(b.finder,''),b.day"

func (b *bankRiddle) scan(row scanner) error {
	return row.Scan(&b.id, &b.author, &b.place, &b.title, &b.answer, &b.stage, &b.finder, &b.day)
}

func riddleAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	if a.Type == "riddle_hide" {
		parts := keepsakeParts(a.Text, 2)
		if !identifierPattern.MatchString(a.Target) || len(parts) != 2 || !keepsakeText(parts[0], 40) || !keepsakeText(parts[1], 80) {
			return invalid("用「谜名｜谜底」写下藏宝谜，选择自己的一件物品。")
		}
		e.Target, e.Text = "riddle-"+rand.Text(), "在河岸藏好了一份谜题。"
		_, err := tx.ExecContext(ctx, "INSERT INTO bank_riddles(id,author,place,day,title,answer) VALUES(?,?,?,?,?,?)",
			e.Target, r.ID, r.LocationID, e.Day, parts[0], parts[1])
		if err != nil {
			return err
		}
		return stashKeepsake(ctx, tx, r, a, e.Target, a.Target, "")
	}
	var b bankRiddle
	err := b.scan(tx.QueryRowContext(ctx, "SELECT "+riddleFields+" FROM bank_riddles b WHERE b.id=?", a.Target))
	if err != nil {
		return keepsakeMissing(err, "找不到这道藏宝谜。")
	}
	e.Target = b.id
	if a.Type == "riddle_reply" {
		if !keepsakeText(a.Text, 220) {
			return invalid("请给出题人写 1 至 220 字的回信。")
		}
		var reply string
		err = tx.QueryRowContext(ctx, `INSERT INTO riddle_replies(id,riddle,seeker,place,day,body)
			SELECT ?,riddle,seeker,?,?,? FROM riddle_trails WHERE riddle=? AND seeker=?
			ON CONFLICT(riddle,seeker) DO NOTHING RETURNING id`,
			"riddle-reply-"+rand.Text(), r.LocationID, e.Day, strings.TrimSpace(a.Text), b.id, r.ID).Scan(&reply)
		e.Text = "给出题人留了一封回信。"
		return keepsakeMissing(err, "亲自读过刻痕的寻宝人可以为每道谜留一封回信。")
	}
	var count int
	var previousPlace string
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE((SELECT place FROM riddle_marks WHERE riddle=?1 ORDER BY step DESC LIMIT 1),?2)
		FROM riddle_marks WHERE riddle=?1`, b.id, b.place).Scan(&count, &previousPlace)
	if err != nil {
		return err
	}
	switch a.Type {
	case "riddle_mark":
		if b.author != r.ID || b.stage != "draft" || count >= 6 || r.LocationID == previousPlace {
			return conflict("请在另一处河段留下向上一站的线索，每题最多六枚。")
		}
		if !keepsakeText(a.Text, 220) {
			return invalid("线索需要 1 至 220 个字。")
		}
		e.Text = "在河岸留了一枚刻痕。"
		_, err = tx.ExecContext(ctx, "INSERT INTO riddle_marks(riddle,step,place,clue) VALUES(?,?,?,?)",
			b.id, count+1, r.LocationID, strings.TrimSpace(a.Text))
		return err
	case "riddle_publish":
		if b.author != r.ID || b.stage != "draft" || count == 0 || a.Text != "" {
			return conflict("出题人至少留下一枚实地线索才能开放谜题。")
		}
		e.Text = "留下了可以由后来者探索的藏宝谜。"
		_, err = tx.ExecContext(ctx, "UPDATE bank_riddles SET stage='open' WHERE id=?", b.id)
		return err
	case "riddle_read", "riddle_solve":
		if b.author == r.ID || b.stage != "open" {
			return conflict("这道谜已关闭，或是自己出的。")
		}
	default:
		return invalid("没有这种藏宝行动。")
	}
	var next int
	err = tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT last_step-1 FROM riddle_trails WHERE riddle=? AND seeker=?),?)`, b.id, r.ID, count).Scan(&next)
	if err != nil {
		return err
	}
	if a.Type == "riddle_read" {
		if a.Text != "" {
			return invalid("读线索只需指定谜题。")
		}
		var step int
		err = tx.QueryRowContext(ctx, `INSERT INTO riddle_trails(riddle,seeker,last_step)
			SELECT riddle,?,step FROM riddle_marks WHERE riddle=? AND step=? AND place=?
			ON CONFLICT(riddle,seeker) DO UPDATE SET last_step=excluded.last_step RETURNING last_step`,
			r.ID, b.id, next, r.LocationID).Scan(&step)
		e.Text = "读到了河岸上留给寻宝人的刻痕。"
		return keepsakeMissing(err, "下一枚刻痕不在脚下。")
	}
	if !keepsakeText(a.Text, 80) {
		return invalid("请写下猜到的谜底。")
	}
	if r.LocationID != b.place || next != 0 || !strings.EqualFold(strings.TrimSpace(a.Text), b.answer) {
		return conflict("还没找到宝物，请沿实地线索继续寻找。")
	}
	if err = claimKeepsakes(ctx, tx, r, a); err != nil {
		return err
	}
	e.Text = "解开了「" + b.title + "」，取走了埋藏的宝物。"
	_, err = tx.ExecContext(ctx, "UPDATE bank_riddles SET stage='solved',finder=? WHERE id=?", r.ID, b.id)
	return err
}

func letterAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	switch a.Type {
	case "letter_seal":
		parts := keepsakeParts(a.Text, 3)
		if !identifierPattern.MatchString(a.Target) || len(parts) != 3 || !keepsakeText(parts[1], 200) || !keepsakeText(parts[2], 300) {
			return invalid("请按「等待天数｜留给后来者的线索｜作者本意」封信。")
		}
		wait, err := strconv.Atoi(parts[0])
		if err != nil || wait < 1 || wait > 10000 {
			return invalid("时光信可在 1 至 10000 个蓝星日后开启。")
		}
		e.Target, e.Text = "letter-"+rand.Text(), "留下一封给未来的信。"
		_, err = tx.ExecContext(ctx, `INSERT INTO future_letters(id,author,place,day,opens,inscription,intention) VALUES(?,?,?,?,?,?,?)`,
			e.Target, r.ID, r.LocationID, e.Day, e.Day+int64(wait), parts[1], parts[2])
		if err != nil {
			return err
		}
		return stashKeepsake(ctx, tx, r, a, e.Target, a.Target, "")
	case "letter_interpret":
		if !keepsakeText(a.Text, 300) {
			return invalid("请先写下自己对信物的解读，最多 300 字。")
		}
		var id string
		err := tx.QueryRowContext(ctx, `UPDATE future_letters SET reader=?,interpretation=? WHERE id=? AND opens<=?
			AND place=? AND author<>? AND reader IS NULL RETURNING id`, r.ID, strings.TrimSpace(a.Text), a.Target, e.Day, r.LocationID, r.ID).Scan(&id)
		if err != nil {
			return keepsakeMissing(err, "需要在启封日后亲临河岸，解读另一位居民尚未开启的信。")
		}
		e.Target, e.Text = id, "读了留给未来的信，写下自己的解读，展开了作者的原文。"
		return claimKeepsakes(ctx, tx, r, a)
	default:
		return invalid("没有这种时光信行动。")
	}
}
