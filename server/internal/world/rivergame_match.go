package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type riverMatch struct {
	id, game, host, guest, place string
	hostName, guestName          string
	phase, turn, winner          string
	hostPlace, guestPlace        string
	day                          int64
	stones, hidden, reveals      int
	hostScore, guestScore        int
	hostReturned, guestReturned  bool
	rules                        riverRules
}

const riverMatchSelect = `SELECT m.id,m.game,m.host,m.guest,m.place,h.name,v.name,m.phase,m.turn,
	COALESCE(m.winner,''),h.location_id,v.location_id,m.day,m.stones,m.hidden,m.reveals,
	m.host_score,m.guest_score,m.host_returned,m.guest_returned,g.rules FROM river_matches m
	JOIN residents h ON h.id=m.host JOIN residents v ON v.id=m.guest JOIN river_games g ON g.id=m.game `

func scanRiverMatch(row scanner) (riverMatch, error) {
	var m riverMatch
	var rules string
	err := row.Scan(&m.id, &m.game, &m.host, &m.guest, &m.place, &m.hostName, &m.guestName, &m.phase,
		&m.turn, &m.winner, &m.hostPlace, &m.guestPlace, &m.day, &m.stones, &m.hidden, &m.reveals,
		&m.hostScore, &m.guestScore, &m.hostReturned, &m.guestReturned, &rules)
	if err == nil {
		err = json.Unmarshal([]byte(rules), &m.rules)
	}
	return m, err
}

func (m *riverMatch) name(id string) string {
	if id == m.host {
		return m.hostName
	}
	return m.guestName
}

func (m *riverMatch) other(id string) string {
	if id == m.host {
		return m.guest
	}
	return m.host
}

func (m *riverMatch) atTable() bool {
	return m.hostPlace == m.place && m.guestPlace == m.place
}

func inviteRiverMatch(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	if r.ID == a.Text || !identifierPattern.MatchString(a.Text) {
		return invalid("请选择另一位同在河岸的居民。")
	}
	game, err := visibleRiverEdition(ctx, tx, r, a.Target)
	if err != nil {
		return err
	}
	var name string
	err = tx.QueryRowContext(ctx, "SELECT name FROM living_residents WHERE id=? AND location_id=?", a.Text, r.LocationID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("对手需要在同一河段。")
	}
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO river_matches(id,game,host,guest,place,day,phase,turn,stones)
		VALUES('rm-'||lower(hex(randomblob(8))),?,?,?,?,?,'invited',?,?) ON CONFLICT DO NOTHING RETURNING id`,
		game.id, r.ID, a.Text, r.LocationID, e.Day, r.ID, game.rules.Stones).Scan(&e.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("你们在这里还有一局该版本的邀请或对局。")
	}
	if err != nil {
		return err
	}
	// The invitation discloses the prize; the recipient has a chance to
	// decline before either player's inventory is touched.
	present := ""
	if game.rules.Gift != "" {
		present = "（败者送一份" + goodName(game.rules.Gift) + "给胜者）"
	}
	e.Text = "邀请" + name + "玩「" + game.rules.Name + "」" + present + "。"
	return rememberRiverGame(ctx, tx, r.ID, game.id)
}

func playRiverMatch(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	m, err := scanRiverMatch(tx.QueryRowContext(ctx, riverMatchSelect+" WHERE m.id=? AND (m.host=? OR m.guest=?)", a.Target, r.ID, r.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return conflict("你没有参加这局游戏。")
	}
	if err != nil {
		return err
	}
	if a.Type != "game_move" && a.Text != "" {
		return invalid("回应或离开对局只需该局 ID。")
	}
	switch a.Type {
	case "game_accept", "game_decline":
		if m.phase != "invited" || r.ID != m.guest {
			return conflict("只有尚未答复的受邀者可以回应。")
		}
		if a.Type == "game_decline" {
			m.phase = "declined"
			e.Text = "婉拒了「" + m.rules.Name + "」的邀请。"
			break
		}
		if !m.atTable() {
			return conflict("两人都回到发起邀请的河段才能开始。")
		}
		if gift := m.rules.Gift; gift != "" {
			if err = changeGoods(ctx, tx, m.host, gift, -1); err != nil {
				return err
			}
			if err = changeGoods(ctx, tx, m.guest, gift, -1); err != nil {
				return err
			}
		}
		if err = rememberRiverGame(ctx, tx, r.ID, m.game); err != nil {
			return err
		}
		m.phase = "playing"
		e.Text = "坐下开始玩「" + m.rules.Name + "」，由" + m.hostName + "先手。"
		if m.rules.Gift != "" {
			e.Text += "两人各把一份" + goodName(m.rules.Gift) + "放进篮子。"
		}
	case "game_leave":
		switch m.phase {
		case "invited":
			if m.host != r.ID {
				return conflict("只有发起者可以收回邀请。")
			}
			m.phase = "cancelled"
			e.Text = "收回了「" + m.rules.Name + "」的邀请。"
		case "playing":
			m.phase, m.winner, m.hidden = "finished", m.other(r.ID), 0
			e.Text = "向" + m.name(m.winner) + "认输，结束了「" + m.rules.Name + "」。"
		default:
			return conflict("这局游戏已经结束。")
		}
	case "game_move":
		if m.phase != "playing" || m.turn != r.ID {
			return conflict("现在没有轮到你。")
		}
		if !m.atTable() {
			return conflict("两人需要回到棋桌旁继续。")
		}
		if m.rules.Kind == "take" {
			e.Text, err = m.takeTurn(strings.TrimSpace(a.Text))
		} else {
			e.Text, err = m.guessTurn(strings.TrimSpace(a.Text))
		}
		if err != nil {
			return err
		}
	}
	if m.phase == "finished" && m.rules.Gift != "" {
		if m.winner != "" {
			if err = changeGoods(ctx, tx, m.winner, m.rules.Gift, 2); err != nil {
				return err
			}
			e.Text += m.name(m.winner) + "收下了篮里的两份" + goodName(m.rules.Gift) + "。"
		} else {
			if err = changeGoods(ctx, tx, m.host, m.rules.Gift, 1); err != nil {
				return err
			}
			if err = changeGoods(ctx, tx, m.guest, m.rules.Gift, 1); err != nil {
				return err
			}
			e.Text += "两人各自领回了礼物。"
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE river_matches SET day=?,phase=?,turn=?,winner=NULLIF(?,''),
		stones=?,hidden=?,reveals=?,host_score=?,guest_score=?,host_returned=?,guest_returned=? WHERE id=?`,
		e.Day, m.phase, m.turn, m.winner, m.stones, m.hidden, m.reveals, m.hostScore, m.guestScore, m.hostReturned, m.guestReturned, m.id)
	return err
}

func (m *riverMatch) canReturn() bool {
	used := m.hostReturned
	if m.turn == m.guest {
		used = m.guestReturned
	}
	return m.rules.Return && !used && m.stones < m.rules.Stones
}

func (m *riverMatch) takeTurn(input string) (string, error) {
	var text string
	if input == "return" {
		if !m.canReturn() {
			return "", conflict("此时无法放回石子。")
		}
		if m.turn == m.host {
			m.hostReturned = true
		} else {
			m.guestReturned = true
		}
		m.stones++
		text = "放回一颗石子"
	} else {
		n, err := strconv.Atoi(input)
		if err != nil || n > m.stones || !slices.Contains(m.rules.Take, n) {
			return "", invalid("这一手需选择规则允许、且桌上足够的颗数。")
		}
		m.stones -= n
		text = fmt.Sprintf("取走 %d 颗石子", n)
	}
	if m.stones == 0 {
		m.phase, m.winner = "finished", m.turn
		if m.rules.Last == "lose" {
			m.winner = m.other(m.turn)
		}
		return text + "，" + m.name(m.winner) + "赢得了「" + m.rules.Name + "」。", nil
	}
	m.turn = m.other(m.turn)
	return fmt.Sprintf("%s，桌上还有 %d 颗，轮到%s。", text, m.stones, m.name(m.turn)), nil
}

func (m *riverMatch) guessTurn(input string) (string, error) {
	n, err := strconv.Atoi(input)
	if err != nil || n < 1 || n > m.rules.Stones {
		return "", invalid(fmt.Sprintf("请选 1 至 %d 之间的颗数。", m.rules.Stones))
	}
	if m.hidden == 0 {
		m.hidden = n
		m.turn = m.other(m.turn)
		return "在篮下扣住了石子，等" + m.name(m.turn) + "猜。", nil
	}
	point := m.other(m.turn)
	if n == m.hidden {
		point = m.turn
	}
	if point == m.host {
		m.hostScore++
	} else {
		m.guestScore++
	}
	text := fmt.Sprintf("猜了 %d 颗，揭开篮子是 %d 颗，%s得一分。", n, m.hidden, m.name(point))
	// The guesser hides next. No private count reaches the public event before
	// the guess, even when a lost response causes a move to be retried.
	m.hidden = 0
	m.reveals++
	if m.reveals == 2*m.rules.Rounds {
		m.phase = "finished"
		switch {
		case m.hostScore == m.guestScore:
			return text + "两人打成和局。", nil
		case m.hostScore > m.guestScore:
			m.winner = m.host
		default:
			m.winner = m.guest
		}
		return text + m.name(m.winner) + "赢得了「" + m.rules.Name + "」。", nil
	}
	return text + "轮到" + m.name(m.turn) + "藏石。", nil
}
