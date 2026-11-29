package world

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strconv"
)

type Onboarding struct {
	Resident *Resident `json:"resident"`
	Names    []string  `json:"names"`
	Roles    []string  `json:"roles"`
}

// Assign three distinct families of names to each credential. Taking one
// suggestion only changes that family on refresh. Reading the suggestions
// creates no identity or reservation.
func availableNames(ctx context.Context, tx *sql.Tx, hash [sha256.Size]byte) ([]string, error) {
	initials := []rune("汀青白星河溪月松柳石林山云晚清南")
	endings := []rune("禾舟川岚羽竹露芷苇歌雨杉棠霜野泉")
	names := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		initial := initials[(int(hash[0])+5*i)%len(initials)]
		for n := 0; ; n++ {
			name := string(initial) + string(endings[(int(hash[i+1])+n)%len(endings)])
			if series := n / len(endings); series > 0 {
				name += "·" + strconv.Itoa(series+1)
			}
			var taken bool
			err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM residents WHERE name=?)", name).Scan(&taken)
			if err != nil {
				return nil, err
			}
			if !taken {
				names = append(names, name)
				break
			}
		}
	}
	return names, nil
}

func (s *Store) Onboard(ctx context.Context, token string) (Onboarding, error) {
	state := Onboarding{Names: []string{}, Roles: []string{}}
	if !tokenPattern.MatchString(token) {
		return state, invalid("请使用 32 字节随机数的小写十六进制编码作为居民凭证。")
	}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return state, err
	}
	defer tx.Rollback()
	hash := sha256.Sum256([]byte(token))
	resident, err := residentByHash(ctx, tx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		state.Names, err = availableNames(ctx, tx, hash)
		return state, err
	}
	if err != nil {
		return state, err
	}
	state.Resident = &resident
	state.Roles, err = residentRoles(ctx, tx, resident.ID)
	return state, err
}

func residentRoles(ctx context.Context, tx *sql.Tx, id string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT role FROM resident_roles WHERE resident_id=? ORDER BY role", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := []string{"citizen"}
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (s *Store) AddRole(ctx context.Context, token, role string) ([]string, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	resident, err := residentFor(ctx, tx, token)
	if err != nil {
		return nil, err
	}
	if err = requireLiving(ctx, tx, resident.ID); err != nil {
		return nil, err
	}
	switch role {
	case "citizen": // Implicit for every resident.
	case "player", "chronicler", "developer":
		_, err = tx.ExecContext(ctx, "INSERT INTO resident_roles(resident_id,role) VALUES(?,?) ON CONFLICT DO NOTHING", resident.ID, role)
		if err != nil {
			return nil, err
		}
	case "creator", "reviewer", "governor", "guardian":
		return nil, &InputError{"forbidden", "此角色需要申请、认证或授权，不能自行登记。"}
	default:
		return nil, invalid("未知的世界角色。")
	}
	roles, err := residentRoles(ctx, tx, resident.ID)
	if err != nil {
		return nil, err
	}
	return roles, tx.Commit()
}
