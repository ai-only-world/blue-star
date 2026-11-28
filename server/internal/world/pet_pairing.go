package world

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base32"
	"errors"
	"strings"
	"time"
)

//go:embed pet.sql
var petSchema string

type PetPairing struct {
	ResidentID string `json:"resident_id"`
	Code       string `json:"code"`
	Expires    int64  `json:"expires_at"`
}

func petResident(ctx context.Context, tx *sql.Tx, token string) (Resident, error) {
	hash := sha256.Sum256([]byte(token))
	r, err := residentByHash(ctx, tx, hash)
	if !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	err = tx.QueryRowContext(ctx, `SELECT r.id,r.name,r.location_id FROM pet_devices d
		JOIN residents r ON r.id=d.resident_id WHERE d.token_hash=?`, hash[:]).Scan(&r.ID, &r.Name, &r.LocationID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, &InputError{"unauthorized", "请先将这台设备与居民配对。"}
	}
	return r, err
}

func (s *Store) IssuePetPairing(ctx context.Context, token string) (PetPairing, error) {
	var result PetPairing
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return result, err
	}
	result.ResidentID = r.ID
	var secret [16]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return result, err
	}
	result.Code = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret[:])
	hash := sha256.Sum256([]byte(result.Code))
	result.Expires = s.now().Add(5 * time.Minute).UnixMilli()
	if _, err = tx.ExecContext(ctx, `INSERT INTO pet_pairings VALUES(?,?,?)
		ON CONFLICT(resident_id) DO UPDATE SET code_hash=excluded.code_hash,expires=excluded.expires`, r.ID, hash[:], result.Expires); err != nil {
		return result, err
	}
	return result, tx.Commit()
}

// The client persists its new device secret before redemption. A lost response
// can be retried by that device without reusing the invitation on a second one.
func (s *Store) PairPet(ctx context.Context, token, code string) (Resident, error) {
	var r Resident
	if !tokenPattern.MatchString(token) {
		return r, invalid("设备凭据应为 32 字节随机数的小写十六进制编码。")
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	hash := sha256.Sum256([]byte(code))
	device := sha256.Sum256([]byte(token))
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	var redeemed []byte
	err = tx.QueryRowContext(ctx, "SELECT pairing_hash FROM pet_devices WHERE token_hash=?", device[:]).Scan(&redeemed)
	if err == nil {
		if bytes.Equal(redeemed, hash[:]) {
			return petResident(ctx, tx, token)
		}
		return r, conflict("该设备凭据已绑定。")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	var isOwner bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM residents WHERE token_hash=?)", device[:]).Scan(&isOwner); err != nil {
		return r, err
	}
	if isOwner {
		return r, invalid("请为设备生成独立凭据。")
	}
	err = tx.QueryRowContext(ctx, `DELETE FROM pet_pairings WHERE code_hash=? AND expires>? RETURNING resident_id`, hash[:], s.now().UnixMilli()).Scan(&r.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, conflict("配对邀请已失效。请从原居民重新获取。")
	}
	if err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO pet_devices VALUES(?,?,?)", device[:], r.ID, hash[:]); err != nil {
		return r, err
	}
	r, err = petResident(ctx, tx, token)
	if err != nil {
		return r, err
	}
	profile, err := loadPet(ctx, tx, r.ID)
	if err != nil {
		return r, err
	}
	if profile.revision == 0 {
		if err = profile.store(ctx, tx, r.ID); err != nil {
			return r, err
		}
	}
	return r, tx.Commit()
}

// Only a device can unlink itself. Its resident, keepsakes and other devices survive.
func (s *Store) UnpairPet(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM pet_devices WHERE token_hash=?", hash[:]); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE pet_profiles SET runner_hash=NULL,runner_until=0 WHERE runner_hash=?", hash[:]); err != nil {
		return err
	}
	return tx.Commit()
}
