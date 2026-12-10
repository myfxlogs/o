package hunger

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-39400 锚桩（票桌生命周期探针——交付实据销/前提死亡/陈腐衰减阀）：
// ①契形回执在案未销票→处置销行落（desklife 全域版=CLOSESET 同谓词）；
// ②venue=rejected 引用票→premise-dead 直销行；③note 命中 retired
// template_ref→premise_dead 升件不直杀；④deadline+14d 零活动→
// desk_stale 升件且二次拍不重复（单次）；⑤窗键缺→fail-closed；
// ⑥susp/rulable/claimed 票不碰（禁误杀锚）。

func desklifeFixture(t *testing.T) (*Sensor, *pgxpool.Pool) {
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
	return New(pool, cfg), pool
}

// seedDeskTicket 落一张 desk 工单票（ops_event event='工单'——视图
// 30d 窗内 id=该行 id；ageDays=票龄回拨 filed_ts/deadline/last_active
// 同步老化——decay 判据全吃 filed_ts 派生面）。
func seedDesklifeTicket(t *testing.T, pool *pgxpool.Pool, note string, ageDays float64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('自我','工单','', $1, now()-make_interval(days=>$2)) RETURNING id`,
		note, ageDays).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func desklifeCloseRows(t *testing.T, pool *pgxpool.Pool, id int64) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE event='处置'
		 AND note ~ ('工单#'||$1||'([^0-9]|$)') AND note ~ '销'`, itoa(id)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func desklifeEscCount(t *testing.T, pool *pgxpool.Pool, class, scope string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE event IN ('升件','候票','观测') AND esc_class=$1 AND esc_scope=$2`,
		class, scope).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDesklifeDeliveredSweep(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/foo-deliver: 某件交付", 1)
	// 契形回执（完工回执词位+票号引用——CLOSESET 谓词同款）+O-46996
	// 落地祖先账：落成行尖=回执支尖全 sha（land_queue 净合实锤）。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','完工','', $1)`,
		"完工回执：支已推 O-"+itoa(id)+" @ sha=abcdef1234567890abcdef1234567890abcdef12"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落成 支=fix/x 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff00001111——deploy_watch接力"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("交付实据销行=%d want 1", n)
	}
}

// O-46996 锚：契形回执在案但尖未落地（无落成/部署账）→不销；
// 落成行尖=回执支尖全 sha 补账后→销。过早销票孤儿化根修实证。
func TestDesklifeCloseRequiresAncestor(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/foo-ancestor: 某件交付", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','完工','', $1)`,
		"完工回执：支已推 O-"+itoa(id)+" @ sha=aaaa1111bbbb2222cccc3333dddd4444eeee5555"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("未落地尖误销=%d want 0（回执在案≠已上线）", n)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落成 支=fix/foo-ancestor 尖=aaaa1111bbbb2222cccc3333dddd4444eeee5555 merge=999988887777——deploy_watch接力"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("落成账后销行=%d want 1", n)
	}
}

// TestTicketLandedBaselineShaNoClose 工单#59415 锚：回执同时载支尖全 sha
// 与 master 基线 hex 时，基线已落地不得充支尖落地证据——#59305 形
// （支尖 621ab1d… 未落+基线 ad31ee29d 已落）重放零误销；支尖全 sha
// 落成行补账后才销。
func TestTicketLandedBaselineShaNoClose(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/foo-baseline-sha: 某件交付", 1)
	tip := "621ab1d307913bf5d229f32f612e569b47722596"
	baseline := "ad31ee29d586a43bd1f8afed52b24cd0086c6d7d"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','施工收口','O-'||$1, $2)`,
		itoa(id),
		"[施工收口:O-"+itoa(id)+"] @ sha="+tip+" 支=fix/x 戳=check-green-"+tip+" 基线=master "+baseline[:9]+"(含上游件) 基线sha="+baseline); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('DEPLOY','部署','','deploy ad31ee29d586 rc=0 image=o-core:ad31ee29d586'),
		       ('落地件','落地','','落成 支=feat/base 尖=71d52d59858f35b493323eb7be0a8164e64c231e merge=ad31ee29d586a43bd1f8afed52b24cd0086c6d7d——deploy_watch接力')`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("基线 sha 误充支尖落地销票=%d want 0", n)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落成 支=fix/x 尖="+tip+" merge=999988887777——deploy_watch接力"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("支尖全 sha 精确落成后销行=%d want 1", n)
	}
}

func TestDesklifePremiseVenueRejected(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		 VALUES('dead-venue','cex-perp','rejected',false)`); err != nil {
		t.Fatal(err)
	}
	id := seedDesklifeTicket(t, pool, "工单[venue=dead-venue·达阈清单] P3 资料整理", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("venue判死直销行=%d want 1", n)
	}
}

func TestDesklifePremiseRetiredEscalates(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		 VALUES('TEST-USDT-SWAP','dead_tmpl_x','retired',100)`); err != nil {
		t.Fatal(err)
	}
	id := seedDesklifeTicket(t, pool, "工单/foo-deadref: dead_tmpl_x 族复活评审", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 1 {
		t.Fatalf("premise_dead 升件=%d want 1", n)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("存疑前提误直销=%d want 0", n)
	}
}

// TestDesklifePremisePartialRetiredNoEsc 审计1126-hunger 锚：部分退役族
// ≠族死——deadMixed_tmpl 1退+1活不命中 premise_dead（修前 deskRetiredRefs
// 「任一退役即中」全集收→dir_perp_mom 209退/182活连环假报）。
func TestDesklifePremisePartialRetiredNoEsc(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		 VALUES('M1-USDT-SWAP','deadMixed_tmpl','retired',100),
		       ('M2-USDT-SWAP','deadMixed_tmpl','live',100)`); err != nil {
		t.Fatal(err)
	}
	id := seedDesklifeTicket(t, pool, "工单/foo-mixedref: deadMixed_tmpl 族某面", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 0 {
		t.Fatalf("部分退役族误升 premise_dead=%d want 0（活员排他缺=病灶回潮）", n)
	}
}

// TestDesklifePremiseCrossNotationNoEsc O-46378 锚：跨记号同族——
// 'xn-bar' 全退役但 'xn_bar' 有活员（归一键同族）→NOT EXISTS 活员排他
// 双侧归一比下不判族死不误升（raw 比会漏活员=防御性边界锚）。
func TestDesklifePremiseCrossNotationNoEsc(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		 VALUES('X1-USDT-SWAP','xn-bar','retired',100),
		       ('X2-USDT-SWAP','xn_bar','live',100)`); err != nil {
		t.Fatal(err)
	}
	id := seedDesklifeTicket(t, pool, "工单/foo-xnref: xn-bar 族复活评审", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 0 {
		t.Fatalf("跨记号同族误升 premise_dead=%d want 0（活员排他归一比缺=病灶回潮）", n)
	}
}

// TestDesklifePremiseSkipsNonTicketRows 工单#49841 锚：desk 视图含
// tkind≠'工单' 簿记行（处置/销案 anchor 行——note 永驻引退役名
// 如 #46388 quarter_basis_long）——兜底 note 扫必须限 tkind='工单'
// 白名单，否则非票行历史引名每周期复火 premise_dead（#43502 销后
// #49804 同位再发实证）。对照真票同名仍升=过滤不误伤。
func TestDesklifePremiseSkipsNonTicketRows(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		 VALUES('N1-USDT-SWAP','dead_tmpl_y','retired',100)`); err != nil {
		t.Fatal(err)
	}
	var nonTicket int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('唤知席','工单','', '升件#43502 销——premise实（dead_tmpl_y确全退役）但底票非前提死', now()-interval '1 day')
		 RETURNING id`).Scan(&nonTicket); err != nil {
		t.Fatal(err)
	}
	id := seedDesklifeTicket(t, pool, "工单/foo-deadrefy: dead_tmpl_y 族复活评审", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(nonTicket)); n != 0 {
		t.Fatalf("非票行误升 premise_dead=%d want 0（tkind 白名单缺=病灶回潮）", n)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 1 {
		t.Fatalf("真票 premise_dead 升件=%d want 1（白名单误伤对照）", n)
	}
}

func TestDesklifeDecayOnce(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/foo-stale: 陈旧票", 20) // deadline≈19d前+14d窗→已超
	scope := itoa(id)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskStaleEscClass, scope); n != 1 {
		t.Fatalf("desk_stale 升件=%d want 1", n)
	}
	// 二次拍=单次不刷屏
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskStaleEscClass, scope); n != 1 {
		t.Fatalf("desk_stale 二拍=%d want 1（单次）", n)
	}
}

// O-99870 锚桩：desk_stale 升件 note 截段含跨字节界多字节符——
// 字节截（旧 n[:60]）产非法 UTF-8→INSERT 22021 写败（#79168 实证
// 「invalid byte sequence … 0xe5 0xe2 0x80」）；rune 截后升件须落。
// 票 note=「工单/foo-utf8: 」17B+20×「测」3B=77B/33rune——字节 60
// 正劈第 15 个「测」首字节，旧径必败、新径不截（33rune<60）全须保真。
func TestDesklifeDecayUTF8Boundary(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	note := "工单/foo-utf8: " + strings.Repeat("测", 20)
	if len(note) != 77 {
		t.Fatalf("夹具笔误 len=%d want 77（17B前缀+60B汉字）", len(note))
	}
	id := seedDesklifeTicket(t, pool, note, 20)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatalf("ProbeDeskLifecycle 败（旧径 22021 回潮）: %v", err)
	}
	if n := desklifeEscCount(t, pool, deskStaleEscClass, itoa(id)); n != 1 {
		t.Fatalf("desk_stale 升件=%d want 1", n)
	}
	var got string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE esc_class=$1 AND esc_scope=$2`,
		deskStaleEscClass, itoa(id)).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(got) {
		t.Fatal("升件 note 非法 UTF-8——截断病灶未愈")
	}
	if !strings.Contains(got, strings.Repeat("测", 5)) {
		t.Fatalf("升件 note 截段丢字: %q", got)
	}
}

func TestDesklifeFailClosed(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM app_config WHERE key='dm.hunger.desk_decay_days'`); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(pool, cfg)
	if err := s.ProbeDeskLifecycle(ctx); err == nil {
		t.Fatal("窗键缺=应 fail-closed 报错不探")
	}
}

// 禁误杀锚：挂起票（susp_until 未到）venue 判死也不直销——前提死
// 不等于可越权杀在办挂起面。
func TestDesklifeSuspendedUntouched(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		 VALUES('dead-venue2','cex-perp','rejected',false)`); err != nil {
		t.Fatal(err)
	}
	id := seedDesklifeTicket(t, pool, "工单[venue=dead-venue2·x] P3", 1)
	// 挂起 act 行=ops_event 投影自产（ops_act_parse「挂起条件=裁定——
	// 挂起期限=9999h」出 suspend/adjudication/9999 实测同形）——
	// 工单#53449 直写禁闸后手工 act 行物理拒写；投影径即唯一正形。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('自我','处置','工单',$1)`,
		"工单#"+itoa(id)+" 挂起条件=裁定——挂起期限=9999h"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("挂起票误销=%d want 0", n)
	}
}

// ── O-39410 锚契约锚桩 ─────────────────────────────────────────

// seedAnchoredTicket 显式锚票（sem 锚键先行——derive 见 anchor_type
// 已在=返回空=显式恒赢；anchor_type='manual' 模拟无锚票）。
func seedAnchoredTicket(t *testing.T, pool *pgxpool.Pool, note, atype, aref string, ageDays float64) int64 {
	t.Helper()
	var id int64
	sem := `{"anchor_type":"` + atype + `","anchor_ref":"` + aref + `"}`
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,sem,ts)
		 VALUES('自我','工单','', $1, $2::jsonb, now()-make_interval(days=>$3)) RETURNING id`,
		note, sem, ageDays).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// 锚触发器：venue= 票出生即得 premise/venue:<v> 锚（sem jsonb 键）。
func TestDeskAnchorTriggerDerives(t *testing.T) {
	_, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单[venue=anchor-v·x] P3", 1)
	var at, ar string
	if err := pool.QueryRow(ctx,
		`SELECT sem->>'anchor_type', sem->>'anchor_ref' FROM ops_event WHERE id=$1`, id).
		Scan(&at, &ar); err != nil {
		t.Fatal(err)
	}
	if at != "premise" || ar != "venue:anchor-v" {
		t.Fatalf("锚推导错 at=%s ar=%s", at, ar)
	}
	// 显式锚恒赢——sem 已带 anchor_type 不覆写
	id2 := seedAnchoredTicket(t, pool, "工单[venue=other-v·x] P3", "design", "D-0001", 1)
	if err := pool.QueryRow(ctx,
		`SELECT sem->>'anchor_type', sem->>'anchor_ref' FROM ops_event WHERE id=$1`, id2).
		Scan(&at, &ar); err != nil {
		t.Fatal(err)
	}
	if at != "design" || ar != "D-0001" {
		t.Fatalf("显式锚被覆写 at=%s ar=%s", at, ar)
	}
	// 无可提票=manual
	id3 := seedDesklifeTicket(t, pool, "工单/plain-ticket: 无锚文本", 1)
	if err := pool.QueryRow(ctx,
		`SELECT sem->>'anchor_type' FROM ops_event WHERE id=$1`, id3).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if at != "manual" {
		t.Fatalf("无锚票锚型=%s want manual", at)
	}
}

// 锚径：premise/venue: 硬引用+rejected→直销（①带锚销）。
func TestDesklifeAnchoredVenueCloses(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		 VALUES('av-dead','cex-perp','rejected',false)`); err != nil {
		t.Fatal(err)
	}
	id := seedAnchoredTicket(t, pool, "工单/anchored: 显式锚票", "premise", "venue:av-dead", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("锚径直销行=%d want 1", n)
	}
}

// 锚径：venue 活态→不动作；锚指对象缺席→升件不直杀。
func TestDesklifeAnchoredVenueAliveAndMissing(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		 VALUES('av-alive','cex-perp','recommended',true)`); err != nil {
		t.Fatal(err)
	}
	alive := seedAnchoredTicket(t, pool, "工单/anchored-alive", "premise", "venue:av-alive", 1)
	missing := seedAnchoredTicket(t, pool, "工单/anchored-miss", "premise", "venue:av-ghost", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, alive); n != 0 {
		t.Fatalf("venue 活票误销=%d", n)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(missing)); n != 1 {
		t.Fatalf("锚指缺席升件=%d want 1", n)
	}
	if n := desklifeCloseRows(t, pool, missing); n != 0 {
		t.Fatalf("锚指缺席误销=%d", n)
	}
}

// O-45759：candidate 面缺席回退 fin_venue_roster——venue∨platform 键
// 命中 active/registered=前提活不升件（fin_0257 platform 改名后
// venue:mt5 类锚恒假缺席、裁定后 24h 复火 #42509 实证）；双面皆
// 缺席仍交裁不直杀。
func TestDesklifePremiseRosterFallback(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	// roster platform 命中（candidate 无 'mt5' 行=改名缺席形）
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_roster(venue,proto,platform,cred_ns,state)
		 VALUES('rost-ex','cfd','mt5','rost-ex.mt5','active')`); err != nil {
		t.Fatal(err)
	}
	// roster venue 键命中（registered=活态同救）
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_roster(venue,proto,cred_ns,state)
		 VALUES('rost-reg','cex','rost-reg.x','registered')`); err != nil {
		t.Fatal(err)
	}
	plat := seedAnchoredTicket(t, pool, "工单/anchored-plat", "premise", "venue:mt5", 1)
	reg := seedAnchoredTicket(t, pool, "工单/anchored-reg", "premise", "venue:rost-reg", 1)
	ghost := seedAnchoredTicket(t, pool, "工单/anchored-ghost2", "premise", "venue:no-such-v2", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{plat, reg} {
		if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 0 {
			t.Fatalf("roster 活态锚 id=%d 误升 premise_dead=%d want 0", id, n)
		}
		if n := desklifeCloseRows(t, pool, id); n != 0 {
			t.Fatalf("roster 活态锚 id=%d 误销=%d want 0", id, n)
		}
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(ghost)); n != 1 {
		t.Fatalf("双面缺席锚升件=%d want 1", n)
	}
}

// roster 面有行但非活态（disabled/removed/connecting/degraded）不救——
// 前提存疑仍交裁（active/registered 外不顶替判词）。
func TestDesklifePremiseRosterInactiveStillEscalates(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_roster(venue,proto,cred_ns,state)
		 VALUES('rost-off','cex','rost-off.x','disabled')`); err != nil {
		t.Fatal(err)
	}
	id := seedAnchoredTicket(t, pool, "工单/anchored-off", "premise", "venue:rost-off", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 1 {
		t.Fatalf("roster 非活态锚升件=%d want 1（交裁不直杀）", n)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("roster 非活态锚误销=%d want 0", n)
	}
}

// candidate 面有行=state 恒赢不回退——rejected 直销径不被 roster
// 活态覆盖（验收硬闸：既有直销径语义不动）。
func TestDesklifePremiseCandidateRejectedBeatsRoster(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		 VALUES('rv-dead','cex-perp','rejected',false)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_roster(venue,proto,cred_ns,state)
		 VALUES('rv-dead','cex','rv-dead.x','active')`); err != nil {
		t.Fatal(err)
	}
	id := seedAnchoredTicket(t, pool, "工单/anchored-rv", "premise", "venue:rv-dead", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("candidate rejected 直销行=%d want 1（roster 不得翻案）", n)
	}
}

// 无锚票兜底：manual 锚+note venue=rejected→只升件不直销（②）。
func TestDesklifeUnanchoredVenueEscalatesOnly(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		 VALUES('uv-dead','cex-perp','rejected',false)`); err != nil {
		t.Fatal(err)
	}
	// 显式 manual 锚=无锚票（derive 不动）——note 仍引 rejected venue
	id := seedAnchoredTicket(t, pool, "工单/manual-anchor: venue=uv-dead 旧票形", "manual", "", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskPremiseEscClass, itoa(id)); n != 1 {
		t.Fatalf("无锚兜底升件=%d want 1", n)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("无锚票误直销=%d want 0", n)
	}
}

// O-51607/#53450 机制票三栏契机检：近7d未销机制票缺三词任一→
// mech_three_col 升件一次；三词齐对照零升；二拍不刷屏。
func TestDesklifeMechThreeCol(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	bad := seedDesklifeTicket(t, pool, "工单/foo-mech: 某机制件单修法直装无对抗", 1)
	good := seedDesklifeTicket(t, pool, "工单/foo-mech2: 某机制件——修法候选=甲/乙 被否方案=乙 取舍=丙", 1)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskMechColEscClass, itoa(bad)); n != 1 {
		t.Fatalf("三栏破口升件=%d want 1", n)
	}
	if n := desklifeEscCount(t, pool, deskMechColEscClass, itoa(good)); n != 0 {
		t.Fatalf("带栏对照升件=%d want 0", n)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskMechColEscClass, itoa(bad)); n != 1 {
		t.Fatalf("二拍升件=%d want 1（单次）", n)
	}
}

// O-70300 锚桩：落地配对祖先语义——rebase/merge 移位后簿记尖≠票面
// sha 字面失明根修（实证：直部署 rebase 落地尖与施工收口票面 sha 永不
// 相等，desk 不闭合靠销票契形绕过）。祖先证成=配对落地销；祖先不成/
// git 面缺席=不销（fail-closed 退字面径）。
func TestDesklifeAncestorPairing(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	defer func() {
		desklifeGitFn = defaultDesklifeGit
		desklifeAncestorFn = defaultDesklifeAncestor
	}()

	// 案①rebase 移位：票面 sha=X，簿记尖=Y（X≠Y 且 X 不在落地行 note）——
	// 祖先证成→销。
	id1 := seedDesklifeTicket(t, pool, "工单/foo-rebase: 某件交付", 1)
	tipX := "1111111111111111111111111111111111111111"
	landY := "2222222222222222222222222222222222222222"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','施工收口','O-'||$1, $2)`,
		itoa(id1),
		"[施工收口:O-"+itoa(id1)+"] @ sha="+tipX+" 支=fix/x——收口报"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落成 尖="+landY+" merge=ff实证 直部署——某件交付"); err != nil {
		t.Fatal(err)
	}
	var ancCalls [][2]string
	desklifeGitFn = func(context.Context) bool { return true }
	desklifeAncestorFn = func(_ context.Context, anc, desc string) (bool, error) {
		ancCalls = append(ancCalls, [2]string{anc, desc})
		return anc == tipX && desc == landY, nil
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id1); n != 1 {
		t.Fatalf("祖先配对销行=%d want 1（rebase 移位尖≠票面sha）", n)
	}
	found := false
	for _, c := range ancCalls {
		if c[0] == tipX && c[1] == landY {
			found = true
		}
	}
	if !found {
		t.Fatalf("祖先判未对 (票面%s,簿记尖%s) 起证——calls=%v", tipX[:9], landY[:9], ancCalls)
	}

	// 案②祖先不成：同形落地行但祖先判 false→不销（无关 sha 不误放）。
	id2 := seedDesklifeTicket(t, pool, "工单/foo-unrelated: 某件交付", 1)
	tipU := "3333333333333333333333333333333333333333"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','施工收口','O-'||$1, $2)`,
		itoa(id2),
		"[施工收口:O-"+itoa(id2)+"] @ sha="+tipU+" 支=fix/y——收口报"); err != nil {
		t.Fatal(err)
	}
	desklifeAncestorFn = func(context.Context, string, string) (bool, error) { return false, nil }
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id2); n != 0 {
		t.Fatalf("祖先不成误销=%d want 0（无关 sha 不配对）", n)
	}

	// 案③git 面缺席（o-core 容器同态）：祖先径不启→不销。
	id3 := seedDesklifeTicket(t, pool, "工单/foo-nogit: 某件交付", 1)
	tipN := "4444444444444444444444444444444444444444"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','施工收口','O-'||$1, $2)`,
		itoa(id3),
		"[施工收口:O-"+itoa(id3)+"] @ sha="+tipN+" 支=fix/z——收口报"); err != nil {
		t.Fatal(err)
	}
	desklifeGitFn = func(context.Context) bool { return false }
	called := false
	desklifeAncestorFn = func(context.Context, string, string) (bool, error) {
		called = true
		return true, nil
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("git 面缺席祖先判仍被调用——容器径应静默退字面")
	}
	if n := desklifeCloseRows(t, pool, id3); n != 0 {
		t.Fatalf("git 缺席误销=%d want 0", n)
	}
}
