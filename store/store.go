// Package store wraps the Redis/Valkey database used by safe-pass.
//
// Secrets live in DB 0 under keys of the form "category-domain:tag" with
// AES-GCM encrypted values. DB 1 holds the bcrypt hashed master password
// ("AUTH") and a short lived session marker ("auth-tmp").
package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/abanoub-samy-farhan/safe-pass/client"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

const (
	authKey    = "AUTH"
	sessionKey = "auth-tmp"
	// SessionTTL is how long an unlock stays valid for CLI commands.
	SessionTTL = 5 * time.Minute
)

var (
	ErrNotFound      = errors.New("entry not found")
	ErrWrongPassword = errors.New("wrong master password")
	ErrNoMaster      = errors.New("no master password configured, run `sudo safe-pass init`")
	invalidChars     = regexp.MustCompile(`[-:]`)
)

// Entry identifies one secret.
type Entry struct {
	Category, Domain, Tag string
}

// Key returns the database key of the entry.
func (e Entry) Key() string { return e.Category + "-" + e.Domain + ":" + e.Tag }

func (e Entry) String() string { return e.Category + " › " + e.Domain + ":" + e.Tag }

// Validate checks the naming rules for each part of the entry.
func (e Entry) Validate() error {
	for _, f := range []struct{ name, v string }{
		{"category", e.Category}, {"domain", e.Domain}, {"tag", e.Tag},
	} {
		if strings.TrimSpace(f.v) == "" {
			return fmt.Errorf("%s cannot be empty", f.name)
		}
		if invalidChars.MatchString(f.v) {
			return fmt.Errorf("%s cannot contain '-' or ':'", f.name)
		}
	}
	return nil
}

// ParseKey converts a database key back into an Entry.
func ParseKey(key string) (Entry, bool) {
	cat, rest, ok := strings.Cut(key, "-")
	if !ok {
		return Entry{}, false
	}
	dom, tag, ok := strings.Cut(rest, ":")
	if !ok {
		return Entry{}, false
	}
	return Entry{Category: cat, Domain: dom, Tag: tag}, true
}

// Store is a handle to the vault.
type Store struct {
	db   *redis.Client
	auth *redis.Client
}

// Open creates a Store; it does not touch the network yet.
func Open() *Store {
	return &Store{db: client.InitiateClient(0), auth: client.InitiateClient(1)}
}

// Close releases the connections.
func (s *Store) Close() error {
	err := s.db.Close()
	if e := s.auth.Close(); err == nil {
		err = e
	}
	return err
}

// Ping makes sure the database server is reachable.
func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("cannot reach Redis/Valkey at %s: %w", client.Addr(), err)
	}
	return nil
}

// ---------------------------------------------------------------- auth

// HasMaster reports whether a master password was configured.
func (s *Store) HasMaster(ctx context.Context) (bool, error) {
	n, err := s.auth.Exists(ctx, authKey).Result()
	return n == 1, err
}

// VerifyMaster checks the master password.
func (s *Store) VerifyMaster(ctx context.Context, password string) error {
	hash, err := s.auth.Get(ctx, authKey).Result()
	if err == redis.Nil {
		return ErrNoMaster
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return ErrWrongPassword
	}
	return nil
}

// SetMaster stores a new master password.
func (s *Store) SetMaster(ctx context.Context, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.auth.Set(ctx, authKey, string(hash), 0).Err()
}

// SessionActive reports whether an unlock happened within SessionTTL.
func (s *Store) SessionActive(ctx context.Context) bool {
	n, err := s.auth.Exists(ctx, sessionKey).Result()
	return err == nil && n == 1
}

// StartSession marks the vault as unlocked for SessionTTL.
func (s *Store) StartSession(ctx context.Context) error {
	return s.auth.SetEx(ctx, sessionKey, "1", SessionTTL).Err()
}

// EndSession locks the vault immediately.
func (s *Store) EndSession(ctx context.Context) error {
	return s.auth.Del(ctx, sessionKey).Err()
}

// ---------------------------------------------------------------- entries

// List returns all entries sorted by category, domain and tag.
func (s *Store) List(ctx context.Context) ([]Entry, error) {
	var out []Entry
	iter := s.db.Scan(ctx, 0, "*", 200).Iterator()
	for iter.Next(ctx) {
		if e, ok := ParseKey(iter.Val()); ok {
			out = append(out, e)
		}
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if a.Domain != b.Domain {
			return a.Domain < b.Domain
		}
		return a.Tag < b.Tag
	})
	return out, nil
}

// Exists reports whether the entry exists.
func (s *Store) Exists(ctx context.Context, e Entry) (bool, error) {
	n, err := s.db.Exists(ctx, e.Key()).Result()
	return n == 1, err
}

// Get returns the decrypted secret of an entry.
func (s *Store) Get(ctx context.Context, e Entry) (string, error) {
	enc, err := s.db.Get(ctx, e.Key()).Result()
	if err == redis.Nil {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return utils.Decrypt(enc)
}

// Put encrypts and stores a secret (overwriting any existing value).
func (s *Store) Put(ctx context.Context, e Entry, secret string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	enc, err := utils.Encrypt(secret)
	if err != nil {
		return err
	}
	return s.db.Set(ctx, e.Key(), enc, 0).Err()
}

// Rename moves an entry to a new identity, keeping its secret.
func (s *Store) Rename(ctx context.Context, from, to Entry) error {
	if err := to.Validate(); err != nil {
		return err
	}
	if from == to {
		return nil
	}
	return s.db.Rename(ctx, from.Key(), to.Key()).Err()
}

// Delete removes the given entries and returns how many were deleted.
func (s *Store) Delete(ctx context.Context, entries ...Entry) (int64, error) {
	if len(entries) == 0 {
		return 0, nil
	}
	keys := make([]string, len(entries))
	for i, e := range entries {
		keys[i] = e.Key()
	}
	return s.db.Del(ctx, keys...).Result()
}
