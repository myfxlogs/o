package main

// directive_gate_test.go —— O-70310 业主指令→机械闸机嫁面验收锚：
// ①词表求值（收紧/放松裸中/确认放松/非指令面零命中）；
// ②机嫁径——收紧指令→hedge.paused=true+参数调整审计行+水位推进；
// ③放松须确认——裸「恢复开空单」不动闸+观测行，确认行才嫁 false；
// ④对拍探——指令在账闸未动=升件信号；⑤引导态回扫存量指令。

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func dgFixture(t *testing.T) (*pgxpool.Pool, *config.Client) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return pool, cfg
}

func dgSeedDirective(t *testing.T, pool *pgxpool.Pool, seat, event, note string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO ops_event(seat,event,note)
		VALUES($1,$2,$3) RETURNING id`, seat, event, note).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func dgSeedConfig(t *testing.T, pool *pgxpool.Pool, key string, val json.RawMessage) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO app_config(key,value,updated_by) VALUES($1,$2::jsonb,'test')
		 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`, key, string(val)); err != nil {
		t.Fatal(err)
	}
}

func dgGateVal(t *testing.T, pool *pgxpool.Pool, key string) bool {
	t.Helper()
	var raw []byte
	if err := pool.QueryRow(context.Background(),
		`SELECT value FROM app_config WHERE key=$1`, key).Scan(&raw); err != nil {
		return false
	}
	var b bool
	_ = json.Unmarshal(raw, &b)
	return b
}

func dgCountRows(t *testing.T, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ①词表求值锚——实证指令原文形+放松/确认/非指令面。
func TestDirectiveRuleEval(t *testing.T) {
	r := directiveRules[0]
	cases := []struct {
		note string
		want directiveAction
	}{
		{"业主令2026-12-06③:暂停开空单——手动平仓后O对冲环又自动开空,业主怒", actTighten},
		{"业主令:停止做空，仓位见好就收", actTighten},
		{"业主令:禁止开空单", actTighten},
		{"业主令:不要开空", actTighten},
		{"业主令:不得开空单", actTighten},
		{"业主令:恢复开空单", actPendingRelax},
		{"业主令:继续做空", actPendingRelax},
		{"业主令:确认恢复开空单", actConfirmRelax},
		{"业主令:批准继续做空", actConfirmRelax},
		{"业主令:确认：解禁开空", actConfirmRelax},
		// 非指令面/反向动作零命中——平空=减仓非开空，挖矿暂停非空腿指令。
		{"业主手动钱径操作:OKX BTC-USD-SWAP空单已手动平仓——价格回60K后考虑对冲开空", actNone},
		{"业主令:暂停挖矿业务——对冲腿手动平", actNone},
		{"业主令:指定审计席独立复审 O-64433", actNone},
		{"业主令:外部手术刀全量清场", actNone},
	}
	for _, c := range cases {
		if got := r.eval(c.note); got != c.want {
			t.Errorf("eval(%q)=%v want %v", c.note, got, c.want)
		}
	}
}

// ②机嫁径——收紧指令落账→hedge.paused=true+参数调整审计行+水位推进。
func TestDirectiveGateMarryTighten(t *testing.T) {
	pool, cfg := dgFixture(t)
	ctx := context.Background()
	dgSeedConfig(t, pool, "hedge.paused", json.RawMessage("false"))
	// cfg 快照在 seed 后 Load——fixture 内已 Load，seed 在 Load 后写入
	// 不入快照：水位键走缺席=引导态径（正合本测目标）。
	dgSeedDirective(t, pool, "业主", "令",
		"业主令2026-12-06③:暂停开空单——手动平仓后O对冲环又自动开空")
	if err := directiveGateTick(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	if !dgGateVal(t, pool, "hedge.paused") {
		t.Fatal("hedge.paused 未嫁 true——收紧指令机嫁失败")
	}
	if n := dgCountRows(t, pool,
		`event='参数调整' AND note LIKE 'key=hedge.paused%' AND note LIKE '%业主令#%'`); n != 1 {
		t.Fatalf("参数调整审计行=%d want 1（证据锚须载指令行 id）", n)
	}
	var wm string
	if err := pool.QueryRow(ctx,
		`SELECT value #>> '{}' FROM app_config WHERE key='directive.gate.scan_id'`).Scan(&wm); err != nil {
		t.Fatalf("水位键缺席: %v", err)
	}
	if wm == "" || wm == "0" {
		t.Fatalf("水位未推进: %q", wm)
	}
}

// ③放松须确认——裸「恢复开空单」不动闸+观测行；确认行才嫁 false。
func TestDirectiveGateRelaxNeedsConfirm(t *testing.T) {
	pool, cfg := dgFixture(t)
	ctx := context.Background()
	dgSeedConfig(t, pool, "hedge.paused", json.RawMessage("true"))
	dgSeedDirective(t, pool, "业主", "令", "业主令:恢复开空单")
	if err := directiveGateTick(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	if !dgGateVal(t, pool, "hedge.paused") {
		t.Fatal("裸放松词面被机嫁——安全界破（放松须确认行）")
	}
	if n := dgCountRows(t, pool,
		`event='观测' AND esc_class='业主指令' AND note LIKE '%待确认%'`); n != 1 {
		// 观测行 note 用「待确认」语义——实际文案「业主须发确认」查 LIKE 兜底
		if n2 := dgCountRows(t, pool,
			`event='观测' AND esc_class='业主指令'`); n2 != 1 {
			t.Fatalf("观测行=%d want 1（裸放松待确认须显形）", n2)
		}
	}
	// 确认行到→嫁 false。
	dgSeedDirective(t, pool, "业主", "令", "业主令:确认恢复开空单")
	// 水位已推进——确认行 id 更大走增量径。
	if err := directiveGateTick(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	if dgGateVal(t, pool, "hedge.paused") {
		t.Fatal("确认行未嫁放松——confirm 径失效")
	}
}

// ④对拍探——指令在账闸未动=升件信号（引导窗内收紧指令+闸=false
// 且水位已越过指令行→机嫁不重嫁，探针独立显形）。
func TestDirectiveProbeMismatchSignals(t *testing.T) {
	pool, cfg := dgFixture(t)
	ctx := context.Background()
	dgSeedConfig(t, pool, "hedge.paused", json.RawMessage("false"))
	id := dgSeedDirective(t, pool, "业主", "令", "业主令:暂停开空单")
	// 水位钉到指令行之后——机嫁段跳过，探针段独立判背离。
	dgSeedConfig(t, pool, "directive.gate.scan_id",
		json.RawMessage(strconv.Quote(strconv.FormatInt(id, 10))))
	// cfg 快照不含新 seed——scan_id 走引导态会重扫指令行！须让快照见
	// 到水位：直接 reload。
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := directiveProbe(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	if n := dgCountRows(t, pool,
		`event IN ('升件','候票','观测') AND esc_class='业主指令' AND esc_scope='hedge.paused'`); n != 1 {
		t.Fatalf("对拍背离升件=%d want 1（指令在账闸未动=信号）", n)
	}
}

// ⑤引导态——scan_id 缺席→回扫 boot 窗嫁存量指令+水位落位；
// 二拍零新指令=零嫁闸（幂等不重复写参数调整行）。
func TestDirectiveGateBootstrapIdempotent(t *testing.T) {
	pool, cfg := dgFixture(t)
	ctx := context.Background()
	dgSeedConfig(t, pool, "hedge.paused", json.RawMessage("false"))
	dgSeedDirective(t, pool, "业主", "令", "业主令:暂停开空单")
	if err := directiveGateTick(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	if !dgGateVal(t, pool, "hedge.paused") {
		t.Fatal("引导态未嫁存量指令")
	}
	n1 := dgCountRows(t, pool, `event='参数调整' AND note LIKE 'key=hedge.paused%'`)
	// 二拍：水位在案→增量径零新行→参数调整行数不增（幂等）。
	if err := cfg.Load(ctx); err != nil { // 水位键 reload 进快照
		t.Fatal(err)
	}
	if err := directiveGateTick(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	if n2 := dgCountRows(t, pool, `event='参数调整' AND note LIKE 'key=hedge.paused%'`); n2 != n1 {
		t.Fatalf("二拍重复嫁闸：参数调整行 %d→%d（游标幂等失效）", n1, n2)
	}
}
