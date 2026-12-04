package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

// snapshotLayout matches the historic backup naming so old backups still show up.
const snapshotLayout = "2006-01-02:15:04:05"

var backupPattern = regexp.MustCompile(`^safe-pass-.*\.bin(\.gz)?$`)

type jsonBackup struct {
	Data []RawEntry `json:"data"`
}

// RawEntry is a key with its still-encrypted value, as stored in backups.
type RawEntry struct {
	Key string `json:"key"`
	Val string `json:"value"`
}

// BackupFile describes a snapshot on disk.
type BackupFile struct {
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
}

// Time returns the snapshot time parsed from its name, falling back to mtime.
func (b BackupFile) Time() time.Time {
	name := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(b.Name, "safe-pass-"), ".gz"), ".bin")
	if t, err := time.ParseInLocation(snapshotLayout, name, time.Local); err == nil {
		return t
	}
	return b.ModTime
}

// Backup writes an encrypted, gzip compressed snapshot of every entry and
// returns its path and the number of entries saved.
func (s *Store) Backup(ctx context.Context) (string, int, error) {
	var snap jsonBackup
	iter := s.db.Scan(ctx, 0, "*", 200).Iterator()
	for iter.Next(ctx) {
		val, err := s.db.Get(ctx, iter.Val()).Result()
		if err != nil {
			return "", 0, err
		}
		snap.Data = append(snap.Data, RawEntry{Key: iter.Val(), Val: val})
	}
	if err := iter.Err(); err != nil {
		return "", 0, err
	}
	if len(snap.Data) == 0 {
		return "", 0, errors.New("the vault is empty, nothing to back up")
	}

	plain, err := json.Marshal(snap)
	if err != nil {
		return "", 0, err
	}
	cipher, err := utils.Encrypt(string(plain))
	if err != nil {
		return "", 0, err
	}

	dir := utils.BackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, err
	}
	path := filepath.Join(dir, "safe-pass-"+time.Now().Format(snapshotLayout)+".bin.gz")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, err
	}
	zw := gzip.NewWriter(f)
	zw.Name = strings.TrimSuffix(filepath.Base(path), ".gz")
	if _, err := zw.Write([]byte(cipher)); err != nil {
		f.Close()
		return "", 0, err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return "", 0, err
	}
	return path, len(snap.Data), f.Close()
}

// ListBackups returns snapshots in the backup directory, newest first.
func ListBackups() ([]BackupFile, error) {
	dir := utils.BackupDir()
	items, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []BackupFile
	for _, it := range items {
		if it.IsDir() || !backupPattern.MatchString(it.Name()) {
			continue
		}
		info, err := it.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupFile{
			Name: it.Name(), Path: filepath.Join(dir, it.Name()),
			Size: info.Size(), ModTime: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time().After(out[j].Time()) })
	return out, nil
}

// ReadBackup decrypts a snapshot and returns its entries.
func ReadBackup(path string) ([]RawEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		zr, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("decompressing backup: %w", err)
		}
		defer zr.Close()
		r = zr
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	plain, err := utils.Decrypt(string(bytes.TrimSpace(data)))
	if err != nil {
		return nil, err
	}
	var snap jsonBackup
	if err := json.Unmarshal([]byte(plain), &snap); err != nil {
		return nil, fmt.Errorf("reading backup: %w", err)
	}
	return snap.Data, nil
}

// Conflicts returns the keys of raw entries that already exist in the vault.
func (s *Store) Conflicts(ctx context.Context, entries []RawEntry) (map[string]bool, error) {
	out := map[string]bool{}
	for _, e := range entries {
		n, err := s.db.Exists(ctx, e.Key).Result()
		if err != nil {
			return nil, err
		}
		if n == 1 {
			out[e.Key] = true
		}
	}
	return out, nil
}

// Restore writes raw entries back. Existing keys are only replaced when
// overwrite is true. It returns how many entries were written and skipped.
func (s *Store) Restore(ctx context.Context, entries []RawEntry, overwrite bool) (written, skipped int, err error) {
	for _, e := range entries {
		if overwrite {
			err = s.db.Set(ctx, e.Key, e.Val, 0).Err()
			if err == nil {
				written++
			}
		} else {
			var ok bool
			ok, err = s.db.SetNX(ctx, e.Key, e.Val, 0).Result()
			if ok {
				written++
			} else if err == nil {
				skipped++
			}
		}
		if err != nil {
			return
		}
	}
	return
}
