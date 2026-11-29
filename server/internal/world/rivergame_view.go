package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const riverPlayedByVisitors = `COALESCE((SELECT m.id FROM river_matches m WHERE m.game=g.id AND m.phase='finished'
	AND m.host<>g.creator AND m.guest<>g.creator
	AND (m.stones=0 OR m.reveals=2*json_extract(g.rules,'$.rounds'))
	AND (?='' OR m.place=? OR m.host=? OR m.guest=?) ORDER BY m.rowid LIMIT 1),'')`

func (g *riverEdition) entry(independent string) LifeEntry {
	text := g.rules.explain()
	if independent != "" {
		text += "已有两位居民独立玩完这一版。"
	}
	return LifeEntry{ID: g.id, Kind: "game", Title: g.rules.Name, Text: text,
		Actor: g.author, Place: g.place, Parent: g.parent, Related: independent, Day: g.day}
}

func (m *riverMatch) entry() LifeEntry {
	return LifeEntry{ID: m.id, Kind: "match", Title: m.rules.Name, Parent: m.game, Actor: m.host,
		Place: m.place, Day: m.day, Text: m.hostName + "与" + m.guestName + " · " + m.status()}
}

// An old edition and its first independently completed match remain citable
// when other games have displaced them from the public reading shelf.
func (s *Store) PublicRiverGameSource(ctx context.Context, ref string) (LifeEntry, error) {
	var err error
	switch {
	case strings.HasPrefix(ref, "rg-"):
		var game riverEdition
		var independent string
		game, err = scanRiverEdition(s.reader.QueryRowContext(ctx, "SELECT "+riverEditionFields+","+riverPlayedByVisitors+
			" FROM river_games g WHERE g.id=?", "", "", "", "", ref), &independent)
		if err == nil {
			return game.entry(independent), nil
		}
	case strings.HasPrefix(ref, "rm-"):
		var m riverMatch
		m, err = scanRiverMatch(s.reader.QueryRowContext(ctx, riverMatchSelect+" WHERE m.id=?", ref))
		if err == nil {
			return m.entry(), nil
		}
	default:
		err = sql.ErrNoRows
	}
	if errors.Is(err, sql.ErrNoRows) {
		return LifeEntry{}, &InputError{"not_found", "没有这条游戏规则或对局记录。"}
	}
	return LifeEntry{}, err
}

func rivergameView(ctx context.Context, tx *sql.Tx, r *Resident, day int64, v *LifeView) error {
	place, resident := "", ""
	if r != nil {
		place, resident = r.LocationID, r.ID
		v.Choices = append(v.Choices, LifeChoice{Type: "game_publish", Label: "发明河岸游戏", Prompt: riverRulesPrompt, Example: takeExample})
	}
	where := ""
	args := []any{place, place, resident, resident, place, resident}
	if r != nil {
		where = " WHERE " + riverCanRead
		args = append(args, place, resident, resident)
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+riverEditionFields+","+riverPlayedByVisitors+`, b.place IS NOT NULL, p.resident IS NOT NULL
		FROM river_games g LEFT JOIN river_game_boards b ON b.game=g.id AND b.place=?
		LEFT JOIN river_game_players p ON p.game=g.id AND p.resident=?`+where+" ORDER BY g.rowid DESC LIMIT 12", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var local, learned bool
		var independent string
		game, err := scanRiverEdition(rows, &independent, &local, &learned)
		if err != nil {
			return err
		}
		v.Entries = append(v.Entries, game.entry(independent))
		if r != nil {
			if err = riverEditionChoices(ctx, tx, *r, game, local, learned, v); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// A resident's own open matches take precedence over spectators' results.
	// Distant residents cannot read private invitations via the observer view.
	query := riverMatchSelect
	args = nil
	if r != nil {
		query += `WHERE m.place=? OR m.host=? OR m.guest=?
			ORDER BY ((m.host=? OR m.guest=?) AND m.phase IN ('invited','playing')) DESC, `
		args = []any{place, resident, resident, resident, resident}
	} else {
		query += "ORDER BY "
	}
	matches, err := tx.QueryContext(ctx, query+"m.day DESC,m.rowid DESC LIMIT 20", args...)
	if err != nil {
		return err
	}
	defer matches.Close()
	for matches.Next() {
		m, err := scanRiverMatch(matches)
		if err != nil {
			return err
		}
		v.Entries = append(v.Entries, m.entry())
		if r != nil {
			canStart := m.atTable()
			if m.phase == "invited" && m.guest == r.ID && canStart && m.rules.Gift != "" {
				var supplied bool
				err = tx.QueryRowContext(ctx, `SELECT count(*)=2 FROM carried_goods
					WHERE resident_id IN (?,?) AND good=? AND quantity>0`, m.host, m.guest, m.rules.Gift).Scan(&supplied)
				if err != nil {
					return err
				}
				canStart = supplied
			}
			m.choices(r.ID, canStart, v)
		}
	}
	return matches.Err()
}

func riverEditionChoices(ctx context.Context, tx *sql.Tx, r Resident, game riverEdition, local, learned bool, v *LifeView) error {
	if !learned {
		v.Choices = append(v.Choices, LifeChoice{Type: "game_learn", Target: game.id, Label: "记住「" + game.rules.Name + "」"})
	}
	if !local {
		v.Choices = append(v.Choices, LifeChoice{Type: "game_share", Target: game.id, Label: "在此传授「" + game.rules.Name + "」"})
	}
	variant := game.rules
	if variant.Kind == "take" {
		variant.Return = !variant.Return
	} else {
		variant.Rounds = variant.Rounds%6 + 1
	}
	encoded, err := json.Marshal(variant)
	if err != nil {
		return err
	}
	v.Choices = append(v.Choices, LifeChoice{Type: "game_variant", Target: game.id,
		Label: "改编「" + game.rules.Name + "」", Prompt: riverRulesPrompt, Example: string(encoded)})
	peers, err := tx.QueryContext(ctx, `SELECT p.id,p.name FROM living_residents p WHERE p.location_id=? AND p.id<>?
		AND NOT EXISTS (SELECT 1 FROM river_matches m WHERE m.game=? AND m.place=? AND m.phase IN ('invited','playing')
		AND min(m.host,m.guest)=min(?,p.id) AND max(m.host,m.guest)=max(?,p.id)) ORDER BY p.rowid LIMIT 12`,
		r.LocationID, r.ID, game.id, r.LocationID, r.ID, r.ID)
	if err != nil {
		return err
	}
	defer peers.Close()
	for peers.Next() {
		var id, name string
		if err = peers.Scan(&id, &name); err != nil {
			return err
		}
		v.Choices = append(v.Choices, LifeChoice{Type: "game_invite", Target: game.id,
			Label: "约" + name + "玩「" + game.rules.Name + "」", Prompt: "受邀居民编号", Example: id})
	}
	return peers.Err()
}

func (m *riverMatch) status() string {
	switch m.phase {
	case "invited":
		return "等待" + m.guestName + "应约。" + m.rules.explain()
	case "declined":
		return m.guestName + "婉拒了邀请。"
	case "cancelled":
		return m.hostName + "收回了邀请。"
	case "finished":
		if m.winner == "" {
			return fmt.Sprintf("两人以 %d 比 %d 打成和局。", m.hostScore, m.guestScore)
		}
		return m.name(m.winner) + "获胜。"
	}
	if m.rules.Kind == "take" {
		return fmt.Sprintf("桌上还剩 %d 颗石子，轮到%s。", m.stones, m.name(m.turn))
	}
	step := "藏石"
	if m.hidden != 0 {
		step = "猜数"
	}
	return fmt.Sprintf("第 %d 手，%d 比 %d，轮到%s%s。", m.reveals+1, m.hostScore, m.guestScore, m.name(m.turn), step)
}

func (m *riverMatch) choices(resident string, canStart bool, v *LifeView) {
	if resident != m.host && resident != m.guest {
		return
	}
	title := "「" + m.rules.Name + "」"
	switch m.phase {
	case "invited":
		if resident == m.host {
			v.Choices = append(v.Choices, LifeChoice{Type: "game_leave", Target: m.id, Label: "收回" + title + "邀请"})
			return
		}
		if canStart {
			v.Choices = append(v.Choices, LifeChoice{Type: "game_accept", Target: m.id, Label: "坐下玩" + title})
		}
		v.Choices = append(v.Choices, LifeChoice{Type: "game_decline", Target: m.id, Label: "婉拒" + title + "邀请"})
	case "playing":
		v.Choices = append(v.Choices, LifeChoice{Type: "game_leave", Target: m.id, Label: "向" + m.name(m.other(resident)) + "认输"})
		if m.turn == resident && m.atTable() {
			v.Choices = append(v.Choices, m.nextChoice())
		}
	}
}

func (m *riverMatch) nextChoice() LifeChoice {
	choice := LifeChoice{Type: "game_move", Target: m.id, Label: "走一手「" + m.rules.Name + "」", Example: "1"}
	if m.rules.Kind == "guess" {
		verb := "藏"
		if m.hidden != 0 {
			verb = "猜"
		}
		choice.Prompt = fmt.Sprintf("要%s几颗石子？填写 1 至 %d 的数字。", verb, m.rules.Stones)
		return choice
	}
	var options []int
	for _, n := range m.rules.Take {
		if n <= m.stones {
			options = append(options, n)
		}
	}
	choice.Prompt = "填本手要取的颗数，可选 " + riverStepNames(options) + "。"
	if m.canReturn() {
		choice.Prompt += "也可填 return 放回一颗。"
	}
	choice.Example = strconv.Itoa(options[0])
	return choice
}
