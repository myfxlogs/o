package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"o/internal/platform/cryptoutil"
)

// fakeStore app_secrets+ops_event 双表仿真——upsert Exec 捕 ct 落 db，
// SELECT 回读同件（回环自验链全真，DB 壳为假）。
type fakeStore struct {
	db        map[string][]byte
	execs     []string
	execArgs  [][]any
	failAudit bool
}

func (s *fakeStore) QueryRow(_ context.Context, sql string, args ...any) pgxRow {
	if !strings.Contains(sql, "app_secrets") {
		return &fakeRow{err: errors.New("unexpected query: " + sql)}
	}
	return &fakeRow{ct: s.db[args[0].(string)]}
}

func (s *fakeStore) Exec(_ context.Context, sql string, args ...any) (int64, error) {
	s.execs = append(s.execs, sql)
	s.execArgs = append(s.execArgs, args)
	if strings.Contains(sql, "app_secrets") {
		s.db[args[0].(string)] = args[1].([]byte)
		return 1, nil
	}
	if s.failAudit {
		return 0, errors.New("audit boom")
	}
	return 1, nil
}

type fakeRow struct {
	ct  []byte
	err error
}

func (r *fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*[]byte) = r.ct
	return nil
}

var testMK = []byte("secput-test-master-key-32bytes!")

func TestIngestRoundtrip(t *testing.T) {
	st := &fakeStore{db: map[string][]byte{}}
	plain := "s3cr3t-value-never-in-logs"
	res, err := ingest(context.Background(), st, testMK, ingestSpec{
		key: "venue.test.api_key", plain: plain, src: "file:drop.txt",
		seat: "ops", ticket: "O-60890",
	})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if res.key != "venue.test.api_key" || res.fp != fp8(plain) || res.rows != 1 {
		t.Fatalf("result=%+v", res)
	}
	// 审计行三要素在、明文永不在。
	var auditNote string
	for i, sql := range st.execs {
		if strings.Contains(sql, "ops_event") {
			auditNote = st.execArgs[i][2].(string)
		}
	}
	if auditNote == "" {
		t.Fatal("缺 ops_event 审计 Exec")
	}
	for _, want := range []string{"key=venue.test.api_key", "fp=" + fp8(plain), "src=file:drop.txt"} {
		if !strings.Contains(auditNote, want) {
			t.Fatalf("审计 note 缺 %q: %q", want, auditNote)
		}
	}
	if strings.Contains(auditNote, plain) {
		t.Fatalf("审计 note 载明文违例: %q", auditNote)
	}
}

func TestIngestVerifyMismatch(t *testing.T) {
	st := &fakeStore{db: map[string][]byte{}}
	// SELECT 恒回异值密文（upsert 正常落库——仿回读面错位/密文损）。
	other, _ := cryptoutil.Seal(testMK, "other-value")
	st2 := &mismatchStore{fakeStore: st, bad: other}
	_, err := ingest(context.Background(), st2, testMK, ingestSpec{
		key: "k", plain: "mine", src: "stdin", seat: "ops",
	})
	if err == nil || !strings.Contains(err.Error(), "回环自验") {
		t.Fatalf("预期回环自验败, got %v", err)
	}
}

// mismatchStore SELECT 恒回 bad 密文（upsert 正常走 fakeStore）。
type mismatchStore struct {
	*fakeStore
	bad []byte
}

func (s *mismatchStore) QueryRow(ctx context.Context, sql string, args ...any) pgxRow {
	return &fakeRow{ct: s.bad}
}

func TestIngestAuditFail(t *testing.T) {
	st := &fakeStore{db: map[string][]byte{}, failAudit: true}
	_, err := ingest(context.Background(), st, testMK, ingestSpec{
		key: "k", plain: "v", src: "stdin", seat: "ops",
	})
	if err == nil || !strings.Contains(err.Error(), "审计行") {
		t.Fatalf("预期审计败上浮, got %v", err)
	}
}

func TestFp8(t *testing.T) {
	// sha256("hello")=2cf24dba5fb0…——前 8 hex 钉死。
	if got := fp8("hello"); got != "2cf24dba" {
		t.Fatalf("fp8=%q", got)
	}
}

func TestShredFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "drop.txt")
	if err := os.WriteFile(p, []byte("plaintext-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := shredFile(p); err != nil {
		t.Fatalf("shred: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("源文件应已删, stat err=%v", err)
	}
	if err := shredFile(p); err == nil {
		t.Fatal("二次 shred 应败（文件已无）")
	}
}
