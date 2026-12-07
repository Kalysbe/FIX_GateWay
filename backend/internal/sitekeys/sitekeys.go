// Package sitekeys keeps the keys of the exchange websites to the site API
// (siteapi): issued and revoked in the console (поручение пользователя
// 07.12.2026), stored in the gateway database as SHA-256 only.
package sitekeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	StatusActive  = "ACTIVE"
	StatusRevoked = "REVOKED"

	// keyPrefix marks a site key, so it is not taken for a broker token.
	keyPrefix = "kse_site_"
	// shownPrefix is how much of a key the console shows to tell keys apart.
	shownPrefix = len(keyPrefix) + 8

	maxNameLength        = 100
	maxDescriptionLength = 500
)

var (
	ErrInvalidName = errors.New("название сайта: от 1 до 100 символов")
	ErrInvalidDesc = errors.New("описание: не длиннее 500 символов")
	ErrNameTaken   = errors.New("у этого сайта уже есть действующий ключ: отзовите его или выберите другое название")
	ErrNotFound    = errors.New("ключ не найден")
)

// Key is one website key, without the key itself.
type Key struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	KeyPrefix   string     `json:"key_prefix"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	CreatedBy   string     `json:"created_by"`
	RevokedAt   *time.Time `json:"revoked_at"`
	RevokedBy   *string    `json:"revoked_by"`
}

// Hash is what the database keeps of a key.
func Hash(raw string) [32]byte { return sha256.Sum256([]byte(raw)) }

// generate makes a new key: the prefix and 32 random bytes in hex (256 bits).
func generate() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return keyPrefix + hex.EncodeToString(b), nil
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const keyColumns = `id, name, description, key_prefix, status, created_at, created_by, revoked_at, revoked_by`

func scanKey(row pgx.Row) (Key, error) {
	var k Key
	err := row.Scan(&k.ID, &k.Name, &k.Description, &k.KeyPrefix, &k.Status, &k.CreatedAt, &k.CreatedBy, &k.RevokedAt, &k.RevokedBy)
	return k, err
}

// List returns every key, active first, newest first.
func (s *Store) List(ctx context.Context) ([]Key, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+keyColumns+` FROM site_keys
ORDER BY status = 'ACTIVE' DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Key{}
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Create issues a key for a website. The key itself is returned only here.
func (s *Store) Create(ctx context.Context, name, description, createdBy string) (Key, string, error) {
	name, description = strings.TrimSpace(name), strings.TrimSpace(description)
	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return Key{}, "", ErrInvalidName
	}
	if utf8.RuneCountInString(description) > maxDescriptionLength {
		return Key{}, "", ErrInvalidDesc
	}
	raw, err := generate()
	if err != nil {
		return Key{}, "", err
	}
	hash := Hash(raw)
	k, err := scanKey(s.pool.QueryRow(ctx, `INSERT INTO site_keys (id, name, description, key_prefix, key_hash, created_by)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+keyColumns,
		uuid.New(), name, description, raw[:shownPrefix], hash[:], strings.TrimSpace(createdBy)))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Key{}, "", ErrNameTaken
	}
	if err != nil {
		return Key{}, "", err
	}
	return k, raw, nil
}

// Revoke stops a key. Revoking a revoked key changes nothing.
func (s *Store) Revoke(ctx context.Context, id uuid.UUID, revokedBy string) (Key, error) {
	k, err := scanKey(s.pool.QueryRow(ctx, `UPDATE site_keys
SET status = 'REVOKED', revoked_at = COALESCE(revoked_at, now()), revoked_by = COALESCE(revoked_by, $2)
WHERE id = $1 RETURNING `+keyColumns, id, strings.TrimSpace(revokedBy)))
	if errors.Is(err, pgx.ErrNoRows) {
		return Key{}, ErrNotFound
	}
	return k, err
}

// Active maps the hash of every active key to its website name. The site API
// reads it with a read-only connection.
func (s *Store) Active(ctx context.Context) (map[[32]byte]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT key_hash, name FROM site_keys WHERE status = 'ACTIVE'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[32]byte]string{}
	for rows.Next() {
		var hash []byte
		var name string
		if err := rows.Scan(&hash, &name); err != nil {
			return nil, err
		}
		if len(hash) != 32 {
			continue
		}
		out[[32]byte(hash)] = name
	}
	return out, rows.Err()
}
