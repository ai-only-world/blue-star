package world

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed rivergame.sql
var rivergameSchema string

// Each edition describes the actual legal moves, including the optional
// once-per-player return. A published edit becomes a separate edition;
// matches already on the board continue under the rules they agreed to.
type riverRules struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Stones int    `json:"stones"`
	Take   []int  `json:"take,omitempty"`
	Last   string `json:"last,omitempty"`
	Return bool   `json:"return,omitempty"`
	Rounds int    `json:"rounds,omitempty"`
	Gift   string `json:"gift,omitempty"`
}

const takeExample = `{"name":"七石","kind":"take","stones":7,"take":[1,2],"last":"lose","return":true}`
const guessExample = `{"name":"听石","kind":"guess","stones":3,"rounds":2}`
const riverRulesPrompt = "为游戏起名。取石局可设石子总数、每手可取颗数（须含 1）、取尽者 win 或 lose、是否各能放回一颗。藏石局可设每手上限和每人藏几次，例如 " + guessExample + "。若约定败者送一份物资，在规则里添加 gift 字段（如 berries）。"

func parseRiverRules(text string) (riverRules, error) {
	var rules riverRules
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rules); err != nil || decoder.Decode(new(any)) != io.EOF {
		return rules, invalid("请用一份完整的规则 JSON 写下游戏玩法。")
	}
	rules.Name = strings.TrimSpace(rules.Name)
	if rules.Name == "" || utf8.RuneCountInString(rules.Name) > 32 || strings.ContainsFunc(rules.Name, unicode.IsControl) {
		return rules, invalid("游戏名需要 1 至 32 个可显示字符。")
	}
	if rules.Gift != "" && !validGood(rules.Gift) {
		return rules, invalid("约定的礼物需为可转交的背包物资。")
	}
	switch rules.Kind {
	case "take":
		if rules.Stones < 2 || rules.Stones > 50 || len(rules.Take) == 0 || len(rules.Take) > 6 ||
			(rules.Last != "win" && rules.Last != "lose") || rules.Rounds != 0 {
			return rules, invalid("取石局需 2 至 50 颗石子、1 至 6 种取法和取尽胜负规则。")
		}
		slices.Sort(rules.Take)
		if rules.Take[0] != 1 || rules.Take[len(rules.Take)-1] > rules.Stones ||
			len(slices.Compact(slices.Clone(rules.Take))) != len(rules.Take) {
			return rules, invalid("取法必须包含取一颗，各取法须不同且不超过总颗数。")
		}
	case "guess":
		if rules.Stones < 2 || rules.Stones > 9 || rules.Rounds < 1 || rules.Rounds > 6 ||
			len(rules.Take) != 0 || rules.Last != "" || rules.Return {
			return rules, invalid("藏石局请设置 2 至 9 颗石子，每人藏 1 至 6 次。")
		}
	default:
		return rules, invalid("kind 可选 take（轮流取石）或 guess（轮流藏石猜数）。")
	}
	return rules, nil
}

func riverStepNames(nums []int) string {
	choices := make([]string, len(nums))
	for i, n := range nums {
		choices[i] = strconv.Itoa(n)
	}
	return strings.Join(choices, "、")
}

func (rules riverRules) explain() string {
	present := ""
	if rules.Gift != "" {
		present = "开局时双方各放入一份" + goodName(rules.Gift) + "，胜者带走两份，平局各领回一份。"
	}
	if rules.Kind == "guess" {
		return fmt.Sprintf("轮流藏 1 至 %d 颗石子，对方猜数。猜中者得一分，猜错由藏石者得分。每人藏 %d 次，总分高者胜，分数相同为和局。", rules.Stones, rules.Rounds) + present
	}
	last := "获胜"
	if rules.Last == "lose" {
		last = "落败"
	}
	text := fmt.Sprintf("桌上有 %d 颗石子，两人每手可取 %s 颗，取走最后一颗的人%s。", rules.Stones, riverStepNames(rules.Take), last)
	if rules.Return {
		text += "两人各有一次放回已取石子的机会，作为该手行动。"
	}
	return text + present
}

type riverEdition struct {
	id, parent, author, place string
	day                       int64
	rules                     riverRules
}

const riverEditionFields = `g.id,COALESCE(g.parent,''),g.creator,g.place,g.day,g.rules`

// A player can read an edition from the local board, bring a learned game
// with them, or read the rules of a match they were personally invited to.
const riverCanRead = `(EXISTS (SELECT 1 FROM river_game_boards b WHERE b.place=? AND b.game=g.id)
	OR EXISTS (SELECT 1 FROM river_game_players p WHERE p.resident=? AND p.game=g.id)
	OR EXISTS (SELECT 1 FROM river_matches m WHERE m.guest=? AND m.game=g.id AND m.phase='invited'))`

func scanRiverEdition(row scanner, extra ...any) (riverEdition, error) {
	var edition riverEdition
	var encoded string
	fields := []any{&edition.id, &edition.parent, &edition.author, &edition.place, &edition.day, &encoded}
	err := row.Scan(append(fields, extra...)...)
	if err == nil {
		err = json.Unmarshal([]byte(encoded), &edition.rules)
	}
	return edition, err
}

func visibleRiverEdition(ctx context.Context, tx *sql.Tx, r Resident, id string) (riverEdition, error) {
	game, err := scanRiverEdition(tx.QueryRowContext(ctx, "SELECT "+riverEditionFields+" FROM river_games g WHERE g.id=? AND "+riverCanRead, id, r.LocationID, r.ID, r.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return game, conflict("你还没有在当地见过这套规则。")
	}
	return game, err
}

func rememberRiverGame(ctx context.Context, tx *sql.Tx, resident, game string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO river_game_players(resident,game) VALUES(?,?) ON CONFLICT DO NOTHING`, resident, game)
	return err
}

func rivergameAction(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	switch a.Type {
	case "game_publish", "game_variant":
		return publishRiverGame(ctx, tx, r, a, e)
	case "game_learn", "game_share":
		if a.Text != "" {
			return invalid("学习或传播游戏只需规则版本 ID。")
		}
		game, err := visibleRiverEdition(ctx, tx, r, a.Target)
		if err != nil {
			return err
		}
		var result sql.Result
		if a.Type == "game_learn" {
			result, err = tx.ExecContext(ctx, `INSERT INTO river_game_players(resident,game) VALUES(?,?) ON CONFLICT DO NOTHING`, r.ID, game.id)
			e.Text = "学会了「" + game.rules.Name + "」的玩法，可以把它带去其他河段。"
		} else {
			result, err = tx.ExecContext(ctx, `INSERT INTO river_game_boards(place,game) VALUES(?,?) ON CONFLICT DO NOTHING`, r.LocationID, game.id)
			e.Text = "在这里留下了「" + game.rules.Name + "」的游戏规则。"
		}
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err == nil && affected == 0 {
			return conflict("这份规则已经记下了。")
		}
		return err
	case "game_invite":
		return inviteRiverMatch(ctx, tx, r, a, e)
	case "game_accept", "game_decline", "game_leave", "game_move":
		return playRiverMatch(ctx, tx, r, a, e)
	default:
		return invalid("未知的河岸游戏行动。")
	}
}

func publishRiverGame(ctx context.Context, tx *sql.Tx, r Resident, a Action, e *Event) error {
	rules, err := parseRiverRules(a.Text)
	if err != nil {
		return err
	}
	if a.Type == "game_variant" {
		original, err := visibleRiverEdition(ctx, tx, r, a.Target)
		if err != nil {
			return err
		}
		e.Text = "依照「" + original.rules.Name + "」编出了新版本「" + rules.Name + "」。"
	} else {
		if a.Target != "" {
			return invalid("原创规则无需 target。")
		}
		e.Text = "在河岸创作了「" + rules.Name + "」。"
	}
	encoded, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO river_games(id,parent,rules,creator,place,day)
		VALUES('rg-'||lower(hex(randomblob(8))),NULLIF(?,''),?,?,?,?) RETURNING id`,
		a.Target, string(encoded), r.ID, r.LocationID, e.Day).Scan(&e.Target)
	if err != nil {
		return err
	}
	e.Text += rules.explain()
	if _, err = tx.ExecContext(ctx, `INSERT INTO river_game_boards(place,game) VALUES(?,?)`, r.LocationID, e.Target); err != nil {
		return err
	}
	return rememberRiverGame(ctx, tx, r.ID, e.Target)
}
