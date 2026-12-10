package capscope

import (
	"context"
	"strings"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-99980 验收锚：种子册语义——Exness=retired 不计 NAV/业绩；
// XM=active o_capital 三面全计；TRON/CMC=owner_operated 只计 NAV
// 账面不进业绩/可部署；Binance=excluded 全 false。
func TestSeedScopesCaliber(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	idx, err := Load(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id   string
		nav  bool
		perf bool
	}{
		{"xmglobal:110660304", true, true},
		{"exness:3001157", false, false},
		{"binance:main", false, false},
		{"tron:operated", true, false}, // venue:<v> 场外 scope——venue 前缀回落解析
		{"cmc:operated", true, false},
	}
	for _, c := range cases {
		s, ok := idx.Resolve(c.id)
		if !ok {
			t.Fatalf("%s 未登记", c.id)
		}
		if s.Included(IncludeNAV) != c.nav || s.Included(IncludePerformance) != c.perf {
			t.Fatalf("%s 计入口径错: %+v", c.id, s)
		}
	}
	// 未登记=fail-closed 不计入任何面。
	if idx.Included("ghost:999", IncludeNAV) {
		t.Fatal("未登记 scope 不得计入")
	}
}

// Retire 原子工作流：scope→retired+三 include false、fin_account
// 对齐 closed、venue 末活口 roster disabled、ops_event 审计行同事务；
// 幂等重入报错；note 空拒（残余权益交代不得空）。
func TestRetireWorkflow(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 造一临时 active scope+账户行（不碰种子）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_capital_scope
		(scope_id,venue,account_id,login,lifecycle_state,capital_role,decision_role,
		 include_in_nav,include_in_performance,include_in_deployable_capital,source,note)
		VALUES('zztest:1','zztest','zztest:1','1','active','o_capital','trade_allowed',
		 true,true,true,'test','退役测件')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_account
		(account_id,venue,account_no,ccy,sub_type,state)
		VALUES('zztest:1','zztest','1','USD','main','active')`); err != nil {
		t.Fatal(err)
	}
	if _, err := Retire(ctx, pool, "zztest:1", "test", ""); err == nil {
		t.Fatal("空 note 应拒——残余权益交代不得空")
	}
	res, err := Retire(ctx, pool, "zztest:1", "test", "残余权益待处理——测试退役")
	if err != nil {
		t.Fatal("退役应成:", err)
	}
	if !res.AccountShut || res.AuditID == 0 {
		t.Fatalf("账户对齐+审计行缺: %+v", res)
	}
	var life, dec string
	var inc bool
	if err := pool.QueryRow(ctx,
		`SELECT lifecycle_state,decision_role,include_in_nav
		 FROM fin_capital_scope WHERE scope_id='zztest:1'`).
		Scan(&life, &dec, &inc); err != nil {
		t.Fatal(err)
	}
	if life != "retired" || dec != "no_decision" || inc {
		t.Fatalf("退役态错: %s/%s/inc=%v", life, dec, inc)
	}
	var st string
	if err := pool.QueryRow(ctx,
		`SELECT state FROM fin_account WHERE account_id='zztest:1'`).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if st != "closed" {
		t.Fatalf("fin_account 应 closed: %s", st)
	}
	// 重入幂等报错。
	if _, err := Retire(ctx, pool, "zztest:1", "test", "again"); err == nil ||
		!strings.Contains(err.Error(), "已 retired") {
		t.Fatalf("重复退役应显形报错: %v", err)
	}
	// 未登记拒。
	if _, err := Retire(ctx, pool, "ghost:9", "test", "x"); err == nil {
		t.Fatal("未登记 scope 退役应拒")
	}
	// 审计行在案。
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='资本范围退役' AND esc_scope='zztest:1'`).
		Scan(&n); err != nil || n != 1 {
		t.Fatalf("审计行应恰一: n=%d err=%v", n, err)
	}
}

// Snapshot 四态分桶——excluded/retired 行显式列示非静默消失。
func TestSnapshotFourStates(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	snap, err := Snapshot(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{"active", "retired", "excluded", "pending"} {
		if _, ok := snap[st]; !ok {
			t.Fatalf("四态键缺 %s", st)
		}
	}
	var ex bool
	for _, s := range snap["retired"] {
		if s.ScopeID == "exness:3001157" {
			ex = true
		}
	}
	if !ex {
		t.Fatal("exness:3001157 应在 retired 桶显式列示")
	}
	var bn bool
	for _, s := range snap["excluded"] {
		if s.ScopeID == "binance:main" {
			bn = true
		}
	}
	if !bn {
		t.Fatal("binance:main 应在 excluded 桶显式列示（负归属腿过滤对应面）")
	}
}

// TestDeployableCapitalScopeGrainOnly CTO 2026-12-10 接口裁定验收锚：
// include_in_deployable_capital=scope 级资本资格开关——真值只表本
// scope 可进可部署资本评估候选集，非 scope 内逐资产 deployable 判据
// （official managed deployable=本列 ∧ O-99995 asset 级
// capital_class 相交后才成立）。机器锚=谓词正交性：同 venue 两
// scope 可独立置位，IncDeploy 不随 IncNAV/IncPerf 派生、不随 venue
// 粒度聚合——消费面若把 scope 级 true 当全资产 deployable 即违约。
func TestDeployableCapitalScopeGrainOnly(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 同 venue 两 scope：A=IncDeploy true 但 IncNAV/IncPerf false
	// （资格开关独立轴——非「全计入即全可部署」派生）；B=全 false。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_capital_scope
		(scope_id,venue,account_id,lifecycle_state,capital_role,decision_role,
		 include_in_nav,include_in_performance,include_in_deployable_capital,source,note)
		VALUES
		('zzdep:a','zzdep','zzdep:a','active','o_capital','observe_only',
		 false,false,true,'test','deployable资格独立轴'),
		('zzdep:b','zzdep','zzdep:b','active','o_capital','observe_only',
		 false,false,false,'test','对照面')`); err != nil {
		t.Fatal(err)
	}
	idx, err := Load(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	sa, ok := idx.Resolve("zzdep:a")
	if !ok {
		t.Fatal("zzdep:a scope 未载")
	}
	if !sa.Included(IncludeDeployableCapital) {
		t.Fatal("IncDeploy=true 应 Included(IncludeDeployableCapital)=true")
	}
	if sa.Included(IncludeNAV) || sa.Included(IncludePerformance) {
		t.Fatal("IncDeploy 不得派生 NAV/业绩计入——三面谓词正交独立轴")
	}
	sb, ok := idx.Resolve("zzdep:b")
	if !ok {
		t.Fatal("zzdep:b scope 未载")
	}
	if sb.Included(IncludeDeployableCapital) {
		t.Fatal("同 venue 邻 scope 不得被 venue 粒度聚合带上 deployable 资格")
	}
	// Snapshot 面直读原值——消费面拿到的是 scope 级资格位，逐资产
	// deployable 判定（∩asset capital_class）属 O-99995 下游职责。
	snap, err := Snapshot(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	var saw bool
	for _, s := range snap["active"] {
		if s.ScopeID == "zzdep:a" {
			saw = true
			if !s.IncDeploy {
				t.Fatal("Snapshot 须直读 scope 级资格位不做资产级推导")
			}
		}
	}
	if !saw {
		t.Fatal("zzdep:a 未入 active 快照桶")
	}
}
