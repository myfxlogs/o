package credput

import (
	"context"
	"errors"
	"strings"
	"testing"

	"o/internal/platform/cryptoutil"
)

// fakeStore app_secrets+ops_event 双表仿真——upsert Exec 捕 ct 落 db，
// SELECT 回读同件（回环自验链全真，DB 壳为假）。自 tools/secput
// main_test.go 迁入——ingest 核心迁 shared 包后测试随核走（O-60950）。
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

var testMK = []byte("credput-test-master-key-32bytes!")

func TestIngestRoundtrip(t *testing.T) {
	st := &fakeStore{db: map[string][]byte{}}
	plain := "s3cr3t-value-never-in-logs"
	res, err := Ingest(context.Background(), st, testMK, Spec{
		Key: "venue.test.api_key", Plain: plain, Src: "file:drop.txt",
		Seat: "ops", Ticket: "O-60890",
	})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if res.Key != "venue.test.api_key" || res.FP != FP8(plain) || res.Rows != 1 {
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
	for _, want := range []string{"key=venue.test.api_key", "fp=" + FP8(plain), "src=file:drop.txt"} {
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
	_, err := Ingest(context.Background(), st2, testMK, Spec{
		Key: "k", Plain: "mine", Src: "stdin", Seat: "ops",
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
	_, err := Ingest(context.Background(), st, testMK, Spec{
		Key: "k", Plain: "v", Src: "stdin", Seat: "ops",
	})
	if err == nil || !strings.Contains(err.Error(), "审计行") {
		t.Fatalf("预期审计败上浮, got %v", err)
	}
}

func TestFP8(t *testing.T) {
	// sha256("hello")=2cf24dba5fb0…——前 8 hex 钉死。
	if got := FP8("hello"); got != "2cf24dba" {
		t.Fatalf("fp8=%q", got)
	}
}

func TestIngestShapeGates(t *testing.T) {
	st := &fakeStore{db: map[string][]byte{}}
	for _, spec := range []Spec{
		{Key: "", Plain: "v", Src: "stdin", Seat: "ops"},
		{Key: "k", Plain: "", Src: "stdin", Seat: "ops"},
		{Key: "k", Plain: strings.Repeat("x", MaxPlain+1), Src: "stdin", Seat: "ops"},
	} {
		if _, err := Ingest(context.Background(), st, testMK, spec); err == nil {
			t.Fatalf("形闸漏放: %+v", spec)
		}
	}
	if len(st.execs) != 0 {
		t.Fatalf("形闸败仍触库: %d execs", len(st.execs))
	}
}
