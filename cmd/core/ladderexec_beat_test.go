package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// lxSeedFrames 落三类输入末帧——evlNote/ashNote/ainNote 契约段。
func lxSeedFrames(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	evlNote, ashNote, ainNote string) {
	t.Helper()
	for _, in := range []struct{ ticket, note string }{
		{"evidence_ladder", evlNote},
		{"alloc_shadow", ashNote},
		{"alloc_inputs", ainNote},
	} {
		if in.note == "" {
			continue
		}
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event
			(seat,event,ticket,note,ts) VALUES('探测席','量表',$1,$2,now())`,
			in.ticket, in.note); err != nil {
			t.Fatal(err)
		}
	}
}

// lxCfgSvc 配置装载——app_config 预种后 Load 快照。
func lxCfgSvc(t *testing.T, ctx context.Context, pool *pgxpool.Pool) coreService {
	t.Helper()
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal("cfg load:", err)
	}
	return coreService{pool: pool, cfg: cfg}
}

// lxCfgSeed 探针帽键+active 开关种子（JSON 标量形——app_config 契约）。
func lxCfgSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, active bool) {
	t.Helper()
	act := "false"
	if active {
		act = "true"
	}
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES
		('exec.probe_notional_usd','50'),('risk.max_notional_usd','100000000'),
		('c2.active',$1)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`, act); err != nil {
		t.Fatal(err)
	}
}

// TestLadderExecShadow 对照拍——c2.active 缺省 false：判定落帧
// （mode=shadow+nxt/eff/cap 机读段）而 app_config 零写（零配置写
// 对照语义）；flip=pending_window（对照窗未满）。
func TestLadderExecShadow(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	lxCfgSeed(t, ctx, pool, false)

	evlNote := "v=f1 " +
		"fam=strat:t1 lvl=4 act=live_small rsug=live_small sug=live_small " +
		"n=8/4 w=6 wl=0.35 t=1.9 mr=0.8 nn=15 reg=2/3 ad=20 surv=90 dead=0 " +
		"frac=0.67 net=0.01 pd=20 pnet=80 | " +
		"fam=strat:t2 lvl=0 act=dormant rsug=dormant sug=dormant " +
		"n=0/0 w=0 wl=0 t=0 mr=0 nn=15 reg=0/3 ad=0 surv=0 dead=0 " +
		"frac=0 net=0 pd=0 pnet=0"
	ashNote := "v=a1 nav=10000 sh=300 act=400 d=-100 over=0 under=1 " +
		"fam=strat:t1 lvl=4 tr=live_small sh=300 act=400 d=-100 bnd= ven= clu= | " +
		"fam=strat:t2 lvl=0 tr=dormant sh=0 act=0 d=0 bnd= ven= clu="
	ainNote := "v=i1 nav=10000 " +
		"fam=strat:t1 act=3 net=0.01:ret_day:20:400:q=ok " +
		"risk=100:50:table:q=ok cap=2000:vol:5000:q=ok " +
		"corr=:nan:0:0:q=unknown liq=1:5:const_exit:q=ok " +
		"cost=10:12:2:usd:30:q=ok"
	lxSeedFrames(t, ctx, pool, evlNote, ashNote, ainNote)

	// 零配置写基线——gate.kill.* 快照面有他族预置键（funding_carry
	// 等），拍前后计数差判；ladder.* 快照零预置=直数断言。
	killBefore := lxCountKeys(t, ctx, pool,
		`SELECT count(*) FROM app_config WHERE key LIKE 'gate.kill.%'`)

	svc := lxCfgSvc(t, ctx, pool)
	svc.ladderExecBeat(ctx)

	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='ladder_exec' ORDER BY id DESC LIMIT 1`).
		Scan(&note); err != nil {
		t.Fatalf("ladder_exec 帧未落（机械落帧纪律违）: %v", err)
	}
	t.Logf("shadow 帧: %s", note)
	for _, seg := range []string{
		"mode=shadow", "flip=pending_window", "evl#",
		"fam=strat:t1", "nxt=live_small", "eff=live_small", "cap=300",
		"fam=strat:t2", "nxt=dormant", "cap=50",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("帧缺段 %q: %s", seg, note)
		}
	}
	ladderN := lxCountKeys(t, ctx, pool,
		`SELECT count(*) FROM app_config WHERE key LIKE 'ladder.%'`)
	if ladderN != 0 {
		t.Fatalf("shadow 期 ladder.* 配置写违例 n=%d", ladderN)
	}
	killAfter := lxCountKeys(t, ctx, pool,
		`SELECT count(*) FROM app_config WHERE key LIKE 'gate.kill.%'`)
	if killAfter != killBefore {
		t.Fatalf("shadow 期 gate.kill.* 新增 %d→%d", killBefore, killAfter)
	}
}

// lxCountKeys 计数助手——app_config 谓词计数。
func lxCountKeys(t *testing.T, ctx context.Context, pool *pgxpool.Pool, q string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestLadderExecShadowCarry shadow 期状态载体=帧流自身——beat1 落
// probe 虚拟态，beat2 证据升档经帧回读 cur=probe→nxt=live_small，
// 全程零配置写。
func TestLadderExecShadowCarry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	lxCfgSeed(t, ctx, pool, false)

	evl1 := "v=f1 fam=strat:t1 lvl=3 act=probe rsug=probe sug=probe " +
		"n=4/2 w=3 wl=0.3 t=1.5 mr=0.4 nn=15 reg=1/3 ad=10 surv=15 dead=0 " +
		"frac=0.33 net=0.001 pd=10 pnet=5"
	ash := "v=a1 nav=10000 sh=300 act=400 d=-100 over=0 under=1 " +
		"fam=strat:t1 lvl=3 tr=live_small sh=300 act=400 d=-100 bnd= ven= clu="
	ain := "v=i1 nav=10000 fam=strat:t1 act=3 net=0.01:ret_day:20:400:q=ok " +
		"risk=100:50:table:q=ok cap=2000:vol:5000:q=ok " +
		"corr=:nan:0:0:q=unknown liq=1:5:const_exit:q=ok " +
		"cost=10:12:2:usd:30:q=ok"
	lxSeedFrames(t, ctx, pool, evl1, ash, ain)
	killBefore := lxCountKeys(t, ctx, pool,
		`SELECT count(*) FROM app_config WHERE key LIKE 'gate.kill.%'`)

	svc := lxCfgSvc(t, ctx, pool)
	svc.ladderExecBeat(ctx)
	var n1 string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='ladder_exec' ORDER BY id DESC LIMIT 1`).
		Scan(&n1); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(n1, "nxt=probe") {
		t.Fatalf("beat1 未落 probe: %s", n1)
	}

	// 证据升档——新 evidence_ladder 帧 sug=live_small lvl=4（O-70500
	// 墙钟滞回已在上游把关，本拍只消费档源）。
	evl2 := "v=f2 fam=strat:t1 lvl=4 act=live_small rsug=live_small sug=live_small " +
		"n=8/4 w=6 wl=0.35 t=1.9 mr=0.8 nn=15 reg=2/3 ad=20 surv=90 dead=0 " +
		"frac=0.67 net=0.01 pd=20 pnet=80"
	lxSeedFrames(t, ctx, pool, evl2, "", "")
	svc.ladderExecBeat(ctx)
	var n2 string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='ladder_exec' ORDER BY id DESC LIMIT 1`).
		Scan(&n2); err != nil {
		t.Fatal(err)
	}
	t.Logf("carry 帧: %s", n2)
	if !strings.Contains(n2, "fam=strat:t1") ||
		!strings.Contains(n2, "cur=probe") ||
		!strings.Contains(n2, "nxt=live_small") ||
		!strings.Contains(n2, "do=up") {
		t.Fatalf("beat2 升档迁移未现（帧流虚拟态断链）: %s", n2)
	}
	if ladderN := lxCountKeys(t, ctx, pool,
		`SELECT count(*) FROM app_config WHERE key LIKE 'ladder.%'`); ladderN != 0 {
		t.Fatalf("shadow 期配置写违例 n=%d", ladderN)
	}
	if killAfter := lxCountKeys(t, ctx, pool,
		`SELECT count(*) FROM app_config WHERE key LIKE 'gate.kill.%'`); killAfter != killBefore {
		t.Fatalf("shadow 期 gate.kill.* 新增 %d→%d", killBefore, killAfter)
	}
}

// TestLadderExecActive active 期执行拍——升档=DMSet 写
// ladder.st/cap/stt+参数调整账行（证据锚 evl#<id>）；二拍同输入
// 幂等零写（状态/帽不变→无新账行）。
func TestLadderExecActive(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	lxCfgSeed(t, ctx, pool, true)

	evlNote := "v=f1 fam=strat:t1 lvl=4 act=live_small rsug=live_small sug=live_small " +
		"n=8/4 w=6 wl=0.35 t=1.9 mr=0.8 nn=15 reg=2/3 ad=20 surv=90 dead=0 " +
		"frac=0.67 net=0.01 pd=20 pnet=80"
	ashNote := "v=a1 nav=10000 fam=strat:t1 act=3 net=0.01:ret_day:20:400:q=ok " +
		"risk=100:50:table:q=ok cap=2000:vol:5000:q=ok " +
		"corr=:nan:0:0:q=unknown liq=1:5:const_exit:q=ok " +
		"cost=10:12:2:usd:30:q=ok sh=300"
	ainNote := "v=i1 nav=10000 fam=strat:t1 act=3 net=0.01:ret_day:20:400:q=ok " +
		"risk=100:50:table:q=ok cap=2000:vol:5000:q=ok " +
		"corr=:nan:0:0:q=unknown liq=1:5:const_exit:q=ok " +
		"cost=10:12:2:usd:30:q=ok"
	lxSeedFrames(t, ctx, pool, evlNote, ashNote, ainNote)

	svc := lxCfgSvc(t, ctx, pool)
	svc.ladderExecBeat(ctx)

	// 执行面落账——st/cap/stt 三键+值断言（cap=min(should300,alloc2000)=300）。
	var st, capV string
	var stt int64
	if err := pool.QueryRow(ctx, `SELECT value#>>'{}' FROM app_config
		WHERE key='ladder.st.strat:t1'`).Scan(&st); err != nil {
		t.Fatalf("ladder.st 未写: %v", err)
	}
	if st != "live_small" {
		t.Fatalf("ladder.st=%q want live_small", st)
	}
	if err := pool.QueryRow(ctx, `SELECT (value#>>'{}')::float8 FROM app_config
		WHERE key='ladder.cap.strat:t1.usd'`).Scan(&capV); err != nil {
		t.Fatalf("ladder.cap 未写: %v", err)
	}
	if capV != "300" {
		t.Fatalf("ladder.cap=%s want 300（三线取小）", capV)
	}
	if err := pool.QueryRow(ctx, `SELECT (value#>>'{}')::bigint FROM app_config
		WHERE key='ladder.stt.strat:t1'`).Scan(&stt); err != nil {
		t.Fatalf("ladder.stt 未写: %v", err)
	}
	if stt <= 0 {
		t.Fatalf("stt=%d 非正", stt)
	}
	// 参数调整账行——DMSet 三列账，证据锚必携 evl#<帧id>。
	var n int
	var ev string
	if err := pool.QueryRow(ctx, `SELECT count(*), max(note) FROM ops_event
		WHERE event='参数调整' AND ticket='O-70510'`).Scan(&n, &ev); err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("参数调整账行不足 n=%d（st/cap/stt 三写应各一行）", n)
	}
	if !strings.Contains(ev, "evl#") {
		t.Fatalf("证据锚缺席: %s", ev)
	}
	// 帧面 mode=active。
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='ladder_exec' ORDER BY id DESC LIMIT 1`).
		Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "mode=active") {
		t.Fatalf("帧 mode 非 active: %s", note)
	}

	// 二拍同输入——幂等零写（st/cap/stt 不变→无新参数调整行）。
	before := n
	svc.ladderExecBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='参数调整' AND ticket='O-70510'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != before {
		t.Fatalf("幂等违例——二拍新增参数调整行 %d→%d", before, n)
	}
}

// TestLadderExecActiveTransitions 降档对称/退役闸/样本不足拒升
// 三迁移全谱——active 期写径逐键断言。
func TestLadderExecActiveTransitions(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	lxCfgSeed(t, ctx, pool, true)

	// 执行面预态——t3 dormant 滞留 40d（退役窗 30d 满）、
	// t4 live_small 帽 300（降档对称收紧原料）。
	sttOld := time.Now().UTC().AddDate(0, 0, -40).Unix()
	sttRecent := time.Now().UTC().Add(-100 * time.Second).Unix()
	for _, q := range []struct {
		k string
		v string
	}{
		{"ladder.st.strat:t3", `"dormant"`},
		{"ladder.stt.strat:t3", fmt.Sprint(sttOld)},
		{"ladder.cap.strat:t3.usd", "50"},
		{"ladder.st.strat:t4", `"live_small"`},
		{"ladder.stt.strat:t4", fmt.Sprint(sttRecent)},
		{"ladder.cap.strat:t4.usd", "300"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
			VALUES($1,$2::jsonb) ON CONFLICT (key) DO UPDATE SET value=$2::jsonb`,
			q.k, q.v); err != nil {
			t.Fatal(err)
		}
	}

	evlNote := "v=f1 " +
		// t3 dormant 滞留满窗→retired+gate.kill+cap=0。
		"fam=strat:t3 lvl=0 act=dormant rsug=dormant sug=dormant " +
		"n=0/0 w=0 wl=0 t=0 mr=0 nn=15 reg=0/3 ad=0 surv=0 dead=0 " +
		"frac=0 net=0 pd=0 pnet=0 | " +
		// t4 live_small→probe 降档→cooling:probe+帽即收 50。
		"fam=strat:t4 lvl=2 act=probe rsug=probe sug=probe " +
		"n=4/2 w=3 wl=0.3 t=1.5 mr=0.4 nn=15 reg=1/3 ad=10 surv=15 dead=0 " +
		"frac=0.33 net=0.001 pd=10 pnet=5 | " +
		// t5 首见 live_small 但 alloc_shadow 无应配→升档拒落 dormant。
		"fam=strat:t5 lvl=4 act=live_small rsug=live_small sug=live_small " +
		"n=8/4 w=6 wl=0.35 t=1.9 mr=0.8 nn=15 reg=2/3 ad=20 surv=90 dead=0 " +
		"frac=0.67 net=0.01 pd=20 pnet=80"
	ashNote := "v=a1 nav=10000 sh=600 act=400 d=-200 over=0 under=2 " +
		"fam=strat:t3 lvl=0 tr=dormant sh=0 act=0 d=0 bnd= ven= clu= | " +
		"fam=strat:t4 lvl=2 tr=probe sh=300 act=400 d=-100 bnd= ven= clu= | " +
		"fam=strat:t5 lvl=4 tr=live_small sh=nan act=400 d=nan bnd= ven= clu="
	ainNote := "v=i1 nav=10000 fam=strat:t4 act=3 net=0.01:ret_day:20:400:q=ok " +
		"risk=100:50:table:q=ok cap=2000:vol:5000:q=ok " +
		"corr=:nan:0:0:q=unknown liq=1:5:const_exit:q=ok " +
		"cost=10:12:2:usd:30:q=ok"
	lxSeedFrames(t, ctx, pool, evlNote, ashNote, ainNote)

	svc := lxCfgSvc(t, ctx, pool)
	svc.ladderExecBeat(ctx)

	get := func(k string) string {
		var v string
		if err := pool.QueryRow(ctx,
			`SELECT value#>>'{}' FROM app_config WHERE key=$1`, k).Scan(&v); err != nil {
			return ""
		}
		return v
	}
	// t3 退役三键——st=retired+kill=true+cap=0。
	if get("ladder.st.strat:t3") != "retired" {
		t.Fatalf("t3 st=%q want retired", get("ladder.st.strat:t3"))
	}
	if get("gate.kill.strat:t3") != "true" {
		t.Fatalf("t3 kill=%q want true", get("gate.kill.strat:t3"))
	}
	if get("ladder.cap.strat:t3.usd") != "0" {
		t.Fatalf("t3 cap=%q want 0", get("ladder.cap.strat:t3.usd"))
	}
	// t4 降档对称——st=cooling:probe+cap=50（即收紧不等窗）。
	if get("ladder.st.strat:t4") != "cooling:probe" {
		t.Fatalf("t4 st=%q want cooling:probe", get("ladder.st.strat:t4"))
	}
	if get("ladder.cap.strat:t4.usd") != "50" {
		t.Fatalf("t4 cap=%q want 50", get("ladder.cap.strat:t4.usd"))
	}
	// t5 拒升——st=dormant+cap=50（probe 级封顶不冻采集面）。
	if get("ladder.st.strat:t5") != "dormant" {
		t.Fatalf("t5 st=%q want dormant", get("ladder.st.strat:t5"))
	}
	if get("ladder.cap.strat:t5.usd") != "50" {
		t.Fatalf("t5 cap=%q want 50", get("ladder.cap.strat:t5.usd"))
	}
	// 帧面判词——三族 do/why 机读段在案。
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='ladder_exec' ORDER BY id DESC LIMIT 1`).
		Scan(&note); err != nil {
		t.Fatal(err)
	}
	for _, seg := range []string{"do=kill", "why=dormant_retire",
		"do=dn", "why=tier_dn", "do=refuse", "why=should_missing"} {
		if !strings.Contains(note, seg) {
			t.Fatalf("帧缺判词 %q: %s", seg, note)
		}
	}
}

// TestLadderOpenCap opener 第三 cap 消费面——kill 闸/cap 值/键缺
// 让位/fail-closed 四态+min 帽链并入断言。
func TestLadderOpenCap(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []struct{ k, v string }{
		{"ladder.cap.strat:t1.usd", "300"},
		{"gate.kill.strat:t2", "true"},
		{"ladder.cap.strat:t3.usd", "0"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
			VALUES($1,$2::jsonb)`, q.k, q.v); err != nil {
			t.Fatal(err)
		}
	}
	// 直读面四态。
	if v, w, err := ladderOpenCap(ctx, pool, "strat:t1"); err != nil ||
		v != 300 || w != "cap" {
		t.Fatalf("t1: v=%v w=%q err=%v", v, w, err)
	}
	if _, w, err := ladderOpenCap(ctx, pool, "strat:t2"); err != nil ||
		w != "gate_kill" {
		t.Fatalf("t2 kill: w=%q err=%v", w, err)
	}
	if v, w, err := ladderOpenCap(ctx, pool, "strat:t3"); err != nil ||
		v != 0 || w != "cap" {
		t.Fatalf("t3 cap0: v=%v w=%q err=%v", v, w, err)
	}
	if v, w, err := ladderOpenCap(ctx, pool, "strat:absent"); err != nil ||
		v != 0 || w != "" {
		t.Fatalf("absent: v=%v w=%q err=%v", v, w, err)
	}
	// min 帽链并入——cap 取小/kill 显式拒/cap≤0 显式拒/键缺让位。
	h := hedgeOpener{pool: pool}
	if v, err := h.ladderCapNotional(ctx, "t1", 500); err != nil || v != 300 {
		t.Fatalf("t1 min: v=%v err=%v want 300", v, err)
	}
	if v, err := h.ladderCapNotional(ctx, "t1", 100); err != nil || v != 100 {
		t.Fatalf("t1 下穿: v=%v err=%v want 100", v, err)
	}
	if _, err := h.ladderCapNotional(ctx, "t2", 500); err == nil ||
		!strings.Contains(err.Error(), "retired") {
		t.Fatalf("t2 kill 应显式拒: %v", err)
	}
	if _, err := h.ladderCapNotional(ctx, "t3", 500); err == nil ||
		!strings.Contains(err.Error(), "≤0") {
		t.Fatalf("t3 cap0 应显式拒: %v", err)
	}
	if v, err := h.ladderCapNotional(ctx, "absent", 500); err != nil || v != 500 {
		t.Fatalf("absent 让位: v=%v err=%v want 500", v, err)
	}
}
