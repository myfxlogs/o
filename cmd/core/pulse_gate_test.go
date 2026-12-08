// pulse_gate_test.go —— O-54603 活性脉搏闸全链桩测（真跑零 skip）：
// enabled 模板超龄分级（warn 载量表 / ×2 升件 eval_pulse_stale）、
// candidate/未册不报警、scan 脉搏鲜压住 eval 深冻（17:15 误报病根
// 回归——活性≠产出）、未接脉搏面回退 eval 保守阈、闸心跳量表行+
// 复绿自闭。
package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func pulseSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	template, state string, enabled bool, lastEval, lastScan *time.Time) {
	t.Helper()
	if state != "" { // state=''=未册案——脉冲行在册但模板册无行
		if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_template(template,venue,state,enabled)
			VALUES($1,'okx',$2,$3)`, template, state, enabled); err != nil {
			t.Fatalf("template 种: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_eval_pulse(template,last_eval_ts,last_scan_ts,eval_n_24h,refreshed_at)
		VALUES($1,$2,$3,10,now())`, template, lastEval, lastScan); err != nil {
		t.Fatalf("pulse 种: %v", err)
	}
}

func pulseEscN(t *testing.T, ctx context.Context, pool *pgxpool.Pool, scope string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='eval_pulse_stale' AND esc_scope=$1`, scope).Scan(&n); err != nil {
		t.Fatalf("升件数读: %v", err)
	}
	return n
}

func TestPulseGateStaleEscalation(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	for _, d := range []string{"fin", "md"} {
		if err := pgstore.Migrate(ctx, pool, d); err != nil {
			t.Fatal(d, "migrate:", err)
		}
	}
	c := &coreService{pool: pool}
	deadSince := map[string]time.Time{}
	now := time.Now()
	old := now.Add(-30 * time.Hour) // >2×12h scan 阈=dead 档
	mid := now.Add(-15 * time.Hour) // >12h<24h=warn 档
	anc := now.Add(-80 * time.Hour) // >2×36h eval 回退阈=dead 档

	cases := []struct {
		name     string
		template string
		state    string
		enabled  bool
		lastEval *time.Time
		lastScan *time.Time
		wantEsc  bool
		wantFlag bool // warn 档（载量表名单）
	}{
		{"enabled+scan 深冻→升件", "pg-dead-scan", "enabled", true, &old, &old, true, true},
		{"enabled+scan warn 档→不升件", "pg-warn-scan", "enabled", true, &now, &mid, false, true},
		{"scan 鲜压 eval 深冻→不升件(17:15病根回归)", "pg-frozen-eval", "enabled", true, &anc, &now, false, false},
		{"candidate 深冻→不升件", "pg-cand", "candidate", false, &old, &old, false, false},
		{"未册模板→不升件", "pg-unreg", "", false, &old, &old, false, false},
		{"scan NULL+eval 深冻→升件(回退)", "pg-dead-eval", "enabled", true, &anc, nil, true, true},
		{"enabled 全鲜→不升件", "pg-fresh", "enabled", true, &now, &now, false, false},
	}
	names := make([]string, 0, len(cases))
	for _, tc := range cases {
		pulseSeed(t, ctx, pool, tc.template, tc.state, tc.enabled, tc.lastEval, tc.lastScan)
		names = append(names, tc.template)
	}
	t.Cleanup(func() {
		for _, s := range names {
			pool.Exec(ctx, `DELETE FROM fin_opp_template WHERE template=$1`, s)
			pool.Exec(ctx, `DELETE FROM md_eval_pulse WHERE template=$1`, s)
		}
	})

	c.pulseGateCheck(ctx, deadSince)

	for _, tc := range cases {
		want := 0
		if tc.wantEsc {
			want = 1
		}
		if n := pulseEscN(t, ctx, pool, "eval:"+tc.template); n != want {
			t.Fatalf("%s 升件应=%d: %d", tc.name, want, n)
		}
	}
	// 量表心跳行落账（闸自身活性自证面）。
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='pulse_gate' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("量表心跳行缺: %v", err)
	}
	if !strings.Contains(note, "pg-dead-scan") || !strings.Contains(note, "pg-warn-scan") {
		t.Fatalf("量表名单应载 warn+dead 件: %q", note)
	}
	if strings.Contains(note, "pg-frozen-eval") {
		t.Fatalf("scan 鲜件不应入超龄名单: %q", note)
	}

	// 复绿径：dead-scan 脉搏复鲜→deadSince 清+recoverNote 自闭。
	if _, err := pool.Exec(ctx, `UPDATE md_eval_pulse SET last_scan_ts=now() WHERE template='pg-dead-scan'`); err != nil {
		t.Fatal(err)
	}
	c.pulseGateCheck(ctx, deadSince)
	if _, ok := deadSince["eval_pulse_stale/eval:pg-dead-scan"]; ok {
		t.Fatal("复绿后 deadSince 应清")
	}
	var rec string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='恢复' AND note LIKE '%复绿%' ORDER BY id DESC LIMIT 1`).Scan(&rec); err != nil {
		t.Fatalf("复绿行缺: %v", err)
	}
}
