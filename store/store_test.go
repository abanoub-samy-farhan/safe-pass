package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	mr := miniredis.RunT(t)
	t.Setenv("REDIS_ADDR", mr.Addr())
	t.Setenv("KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("BACKUP", t.TempDir())
	st := Open()
	t.Cleanup(func() { st.Close() })
	return st
}

func TestEntryRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	e := Entry{Category: "passwords", Domain: "github", Tag: "work"}
	if err := st.Put(ctx, e, "hunter2"); err != nil {
		t.Fatal(err)
	}
	got, err := st.Get(ctx, e)
	if err != nil || got != "hunter2" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if _, err := st.Get(ctx, Entry{"passwords", "nope", "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	list, _ := st.List(ctx)
	if len(list) != 1 || list[0] != e {
		t.Fatalf("List = %+v", list)
	}
	if n, _ := st.Delete(ctx, e); n != 1 {
		t.Fatalf("Delete removed %d", n)
	}
}

func TestValidate(t *testing.T) {
	bad := []Entry{{"", "a", "b"}, {"a-b", "c", "d"}, {"a", "c:d", "e"}, {"a", "b", " "}}
	for _, e := range bad {
		if e.Validate() == nil {
			t.Errorf("%+v should be invalid", e)
		}
	}
	if e, ok := ParseKey("tokens-gitlab:ci"); !ok || e != (Entry{"tokens", "gitlab", "ci"}) {
		t.Fatalf("ParseKey = %+v %v", e, ok)
	}
}

func TestMasterAndSession(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	if err := st.VerifyMaster(ctx, "x"); !errors.Is(err, ErrNoMaster) {
		t.Fatalf("expected ErrNoMaster, got %v", err)
	}
	if err := st.SetMaster(ctx, "correct horse"); err != nil {
		t.Fatal(err)
	}
	if err := st.VerifyMaster(ctx, "wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}
	if err := st.VerifyMaster(ctx, "correct horse"); err != nil {
		t.Fatal(err)
	}
	if st.SessionActive(ctx) {
		t.Fatal("session should not be active yet")
	}
	_ = st.StartSession(ctx)
	if !st.SessionActive(ctx) {
		t.Fatal("session should be active")
	}
	_ = st.EndSession(ctx)
	if st.SessionActive(ctx) {
		t.Fatal("session should be ended")
	}
}

func TestBackupRestore(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	a := Entry{"passwords", "github", "work"}
	b := Entry{"tokens", "gitlab", "ci"}
	_ = st.Put(ctx, a, "one")
	_ = st.Put(ctx, b, "two")

	path, n, err := st.Backup(ctx)
	if err != nil || n != 2 {
		t.Fatalf("Backup = %s %d %v", path, n, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	files, err := ListBackups()
	if err != nil || len(files) != 1 {
		t.Fatalf("ListBackups = %+v %v", files, err)
	}

	_ = st.Put(ctx, a, "changed")
	_, _ = st.Delete(ctx, b)

	raw, err := ReadBackup(files[0].Path)
	if err != nil || len(raw) != 2 {
		t.Fatalf("ReadBackup = %+v %v", raw, err)
	}
	conflicts, _ := st.Conflicts(ctx, raw)
	if len(conflicts) != 1 {
		t.Fatalf("conflicts = %v", conflicts)
	}

	w, s, err := st.Restore(ctx, raw, false)
	if err != nil || w != 1 || s != 1 {
		t.Fatalf("Restore(skip) = %d %d %v", w, s, err)
	}
	if v, _ := st.Get(ctx, a); v != "changed" {
		t.Fatalf("skip mode overwrote: %q", v)
	}
	w, _, _ = st.Restore(ctx, raw, true)
	if v, _ := st.Get(ctx, a); w != 2 || v != "one" {
		t.Fatalf("overwrite mode: %d %q", w, v)
	}
}
