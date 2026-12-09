package lifecycle

import (
	"context"
	"strings"
	"testing"
	"time"
)

// T-0521 毕业判词桩测——锚①confGate：样本不足 fail-closed/同额稳流 LB>0 放/
// 混号流 LB≤0 拦；O-41389 硬化锚=零方差条款+符号游程检验（TestConfGateHardening）；
// 锚②fundingEntryGate：perp 方向×rate 同号放/逆号拦/
// 非 perp 腿无条件放/行缺拦；锚③volEntryGate：APR<中位×0.5 拦；
// 锚④macroEventGate：爆点在窗拦/窗内无件放。

func seedFills(t *testing.T, ctx context.Context, r *Runner, sid int64, amts ...float64) {
	t.Helper()
	for _, a := range amts {
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd)
			VALUES($1,'funding','X-USDT-SWAP',$2)`, sid, a); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfGate(t *testing.T) {
	r, ctx := frictionFixture(t)
	sid := mkPaperStrategy(t, ctx, r)
	if ok, _ := r.confGate(ctx, sid, "funding-hedge"); ok {
		t.Fatal("零收入笔应拦（样本不足 fail-closed）")
	}
	seedFills(t, ctx, r, sid, 0.1, 0.1)
	if ok, _ := r.confGate(ctx, sid, "funding-hedge"); ok {
		t.Fatal("2 笔应拦（<5）")
	}
	// O-41389：5 笔同额正 sd=0∧N<8=零方差捷径拦（旧闸三笔即放——本锚先见红）。
	seedFills(t, ctx, r, sid, 0.1, 0.1, 0.1)
	if ok, why := r.confGate(ctx, sid, "funding-hedge"); ok || !strings.Contains(why, "零方差") {
		t.Fatalf("5笔同额正应拦零方差捷径: ok=%v why=%s", ok, why)
	}
	// 8 笔同额正——零方差条款放行径（等额八连=真一致可辩护）。
	seedFills(t, ctx, r, sid, 0.1, 0.1, 0.1)
	if ok, why := r.confGate(ctx, sid, "funding-hedge"); !ok {
		t.Fatalf("8笔同额稳流应放（sd=0 N≥8 零方差放行径）: %s", why)
	}
	// 混号流——大笔负笔插入→LB 翻负拦。
	seedFills(t, ctx, r, sid, -0.5, -0.5, -0.5, -0.5, -0.5, -0.5)
	if ok, _ := r.confGate(ctx, sid, "funding-hedge"); ok {
		t.Fatal("混号流 LB≤0 应拦")
	}
}

// mkPaperStrategyAt 同 mkPaperStrategy 但 inst_id 可参——多策略同 fixture
// 撞 fin_strategy_active_dedupe（inst+template 唯一），异 inst_id 绕开。
func mkPaperStrategyAt(t *testing.T, ctx context.Context, r *Runner, inst string) int64 {
	t.Helper()
	var sid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue)
		VALUES($1,'funding-hedge','paper',50,'short_perp_long_spot','okx')
		RETURNING id`, inst).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	return sid
}

// O-41389 硬化对抗锚：①confMinFills 3→5+零方差条款（sd=0 须 N≥8 方放——
// 杀「三笔等额正秒过」捷径）；②N≥30 符号游程检验（正/非正序列游程过少
// =同向聚簇=独立假设证伪→Z<−1.96 拦；N<30 判词升显式「证据期」行；
// n₁∨n₂=0 全同号=检验退化按零方差条款判）。
func TestConfGateHardening(t *testing.T) {
	r, ctx := frictionFixture(t)
	// 3 笔等额正——旧闸 sd=0 LB=mean>0 秒放；新闸 N=3<5 样本不足拦。
	sid := mkPaperStrategyAt(t, ctx, r, "H1-USDT-SWAP")
	seedFills(t, ctx, r, sid, 0.1, 0.1, 0.1)
	if ok, why := r.confGate(ctx, sid, "funding-hedge"); ok || !strings.Contains(why, "样本不足") {
		t.Fatalf("3笔等额正应拦(N<5): ok=%v why=%s", ok, why)
	}
	// 5 笔异额正 sd>0 LB>0——正常径放行+「证据期」判词在案（N<30 检验未达阈）。
	sid2 := mkPaperStrategyAt(t, ctx, r, "H2-USDT-SWAP")
	seedFills(t, ctx, r, sid2, 0.4, 0.5, 0.6, 0.45, 0.55)
	if ok, why := r.confGate(ctx, sid2, "funding-hedge"); !ok || !strings.Contains(why, "证据期") {
		t.Fatalf("5笔异额正应放+证据期判词: ok=%v why=%s", ok, why)
	}
	// 30 笔符号聚簇（20 正+10 负两簇，序=插入序）——游程检验手工算验：
	// n₁=20 n₂=10 N=30 R=2，E=2·20·10/30+1≈14.33，Var=400·370/(900·29)≈5.67，
	// Z=(2−14.33)/√5.67≈−5.18<−1.96→独立性证伪拦（LB 本身>0 不误伤判据序）。
	sid3 := mkPaperStrategyAt(t, ctx, r, "H3-USDT-SWAP")
	clustered := make([]float64, 0, 30)
	for i := 0; i < 20; i++ {
		clustered = append(clustered, 0.5)
	}
	for i := 0; i < 10; i++ {
		clustered = append(clustered, -0.1)
	}
	seedFills(t, ctx, r, sid3, clustered...)
	if ok, why := r.confGate(ctx, sid3, "funding-hedge"); ok || !strings.Contains(why, "独立性证伪") {
		t.Fatalf("30笔符号聚簇应拦(独立性证伪): ok=%v why=%s", ok, why)
	}
	// 30 笔正负交错——R=30，E=16，Var=450·420/(900·29)≈7.24，
	// Z=(30−16)/√7.24≈+5.21 游程充足+LB>0 放。
	sid4 := mkPaperStrategyAt(t, ctx, r, "H4-USDT-SWAP")
	alt := make([]float64, 0, 30)
	for i := 0; i < 15; i++ {
		alt = append(alt, 0.5, -0.1)
	}
	seedFills(t, ctx, r, sid4, alt...)
	if ok, why := r.confGate(ctx, sid4, "funding-hedge"); !ok {
		t.Fatalf("30笔交错应放(runs test 过): %s", why)
	}
	// 30 笔全同号异额——游程检验退化（n₂=0）按零方差条款判：sd>0→LB 决放。
	sid5 := mkPaperStrategyAt(t, ctx, r, "H5-USDT-SWAP")
	uni := make([]float64, 0, 30)
	for i := 0; i < 30; i++ {
		uni = append(uni, 0.4+0.02*float64(i%5))
	}
	seedFills(t, ctx, r, sid5, uni...)
	if ok, why := r.confGate(ctx, sid5, "funding-hedge"); !ok {
		t.Fatalf("30笔全同号异额应放(退化零方差条款判): %s", why)
	}
}

// O-36961 锚：方向动量族置信序列=alpha 本体（kind='pnl'）——funding 租金
// 附带流不再稀释 LB；carry 族混采不变。生产实证：256/259 paper=dir_perp_mom
// 混采下 funding: pnl≈19:1，LB 测的是租金符号非动量。
func TestConfGateDirAlphaStream(t *testing.T) {
	r, ctx := frictionFixture(t)
	sid := mkPaperStrategy(t, ctx, r)
	// funding 噪声流（混号大方差——混采下 LB 必负）；pnl alpha 流（8 笔异额正——
	// O-41389 后 N≥5 且 sd>0 方过闸，旧 3 笔同额形已被零方差条款拦）。
	seedFills(t, ctx, r, sid, -0.5, 0.02, -0.4, 0.01, -0.3, -0.02)
	for _, a := range []float64{0.08, 0.1, 0.12, 0.09, 0.11, 0.1, 0.095, 0.105} {
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd)
			VALUES($1,'pnl','X-USDT-SWAP',$2)`, sid, a); err != nil {
			t.Fatal(err)
		}
	}
	// dir 族只采 pnl——8 笔异额 sd>0 LB>0 放（funding 噪声不入列）。
	if ok, why := r.confGate(ctx, sid, "dir_perp_mom"); !ok {
		t.Fatalf("dir 族应只采 pnl 流放行: %s", why)
	}
	// 对照：carry 族混采——funding 噪声入列 LB≤0 拦（分流不误伤余族）。
	if ok, _ := r.confGate(ctx, sid, "funding-hedge"); ok {
		t.Fatal("carry 族混采应拦（funding 噪声 LB≤0）")
	}
	// funding-extreme-fade 留混采（funding 即其 alpha 成分）。
	if ok, _ := r.confGate(ctx, sid, "funding-extreme-fade"); ok {
		t.Fatal("funding-extreme-fade 混采应拦")
	}
}

func TestFundingEntryGate(t *testing.T) {
	r, ctx := frictionFixture(t)
	// 非 perp 腿（xvenue mt5 cfd 向）无条件放。
	if ok, _ := r.fundingEntryGate(ctx, "XAUUSD", "short_cfd"); !ok {
		t.Fatal("非 perp 方向应放行（判词只钉 perp 腿）")
	}
	// perp 腿行缺=拦（事实缺不虚构）。
	if ok, _ := r.fundingEntryGate(ctx, "X-USDT-SWAP", "short_perp_long_spot"); ok {
		t.Fatal("funding 行缺应拦（延评不虚构）")
	}
	// 正率+short_perp=同号放；负率=逆号拦。
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate)
		VALUES(now(),'X-USDT-SWAP',0.001)`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.fundingEntryGate(ctx, "X-USDT-SWAP", "short_perp_long_spot"); !ok {
		t.Fatal("正率 short_perp 收租位应放")
	}
	if ok, _ := r.fundingEntryGate(ctx, "X-USDT-SWAP", "long_perp_short_spot"); ok {
		t.Fatal("正率 long_perp=付租位应拦")
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate)
		VALUES(now(),'X-USDT-SWAP',-0.002)`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.fundingEntryGate(ctx, "X-USDT-SWAP", "short_perp_long_spot"); ok {
		t.Fatal("最新负率 short_perp 收租位失守应拦")
	}
	if ok, _ := r.fundingEntryGate(ctx, "X-USDT-SWAP", "long_perp_short_spot"); !ok {
		t.Fatal("负率 long_perp 收租位应放")
	}
}

// O-52666 锚：mt5_dir_mom=信号续存入场判词族（direction 词复用
// long_perp/short_perp 族位约定——腿原语 cfd_* 才是真相面，
// signalalive-hand-registry-drift canon 姊妹案）。族名册漏列落
// default=fundingEntryGate 查不存在的 CFD funding 行=结构性锁死。
// 三案：①proposed∧72h 内=放（不查 md_funding——BTCUSD# 零 funding 行
// 夹具钉死，旧码必「funding 事实缺」红）；②rejected/行陈>72h=延评
// （实证走 dirEntryGate 非无条件放）；③long_perp 至少一例防只修 short 向。
func TestEntryConditionMT5DirMom(t *testing.T) {
	r, ctx := frictionFixture(t)
	// 钉死无 funding 事实面——CFD 键 md_funding 结构性零行（插行=虚构
	// 事实违 fail-closed 律，本测禁种）。
	seedEval := func(verdict string, age string) {
		if _, err := r.pool.Exec(ctx, `DELETE FROM fin_opp_eval WHERE inst_id='BTCUSD#'`); err != nil {
			t.Fatal(err)
		}
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence,ts)
			VALUES('BTCUSD#','mt5_dir_mom',$1,0.08,$2,'{}','{}',now()-$3::interval)`,
			"short_perp", verdict, age); err != nil {
			t.Fatal(err)
		}
	}
	// 案①：short_perp 本向 proposed∧72h 内=放（旧码落 fundingEntryGate
	// →「funding 事实缺」必拦——本断言对旧码先红）。
	seedEval("proposed", "1 hour")
	if ok, why := r.entryCondition(ctx, "BTCUSD#", "mt5_dir_mom", "short_perp", 0); !ok {
		t.Fatalf("mt5_dir_mom 信号续存应放（旧码 funding 事实缺病灶）: %s", why)
	} else if !strings.Contains(why, "信号续存") {
		t.Fatalf("放行判词应=信号续存（实证走 dirEntryGate）: %s", why)
	}
	// 案③：long_perp 同判词放（双向各至少一例）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('BTCUSD#','mt5_dir_mom','long_perp',0.08,'proposed','{}','{}')`); err != nil {
		t.Fatal(err)
	}
	if ok, why := r.entryCondition(ctx, "BTCUSD#", "mt5_dir_mom", "long_perp", 0); !ok {
		t.Fatalf("mt5_dir_mom long_perp 应放: %s", why)
	}
	// 案②a：最新判词 rejected=信号弱化延评（dirEntryGate 判词如实非无条件放）。
	seedEval("rejected", "1 hour")
	if ok, why := r.entryCondition(ctx, "BTCUSD#", "mt5_dir_mom", "short_perp", 0); ok {
		t.Fatal("rejected 本向应延评（信念消亡不进）")
	} else if !strings.Contains(why, "信号弱化") {
		t.Fatalf("延评判词应=信号弱化（dirEntryGate 判词如实）: %s", why)
	}
	// 案②b：行陈>72h=臂停/断供分型延评。
	seedEval("proposed", "80 hours")
	if ok, why := r.entryCondition(ctx, "BTCUSD#", "mt5_dir_mom", "short_perp", 0); ok {
		t.Fatal("评估行陈>72h 应延评")
	} else if !strings.Contains(why, "评估行陈") {
		t.Fatalf("延评判词应=评估行陈: %s", why)
	}
	// 案②c：eval 行全缺=延评不虚构。
	seedEval("proposed", "1 hour")
	if _, err := r.pool.Exec(ctx, `DELETE FROM fin_opp_eval WHERE inst_id='BTCUSD#'`); err != nil {
		t.Fatal(err)
	}
	if ok, why := r.entryCondition(ctx, "BTCUSD#", "mt5_dir_mom", "short_perp", 0); ok {
		t.Fatal("eval 行缺应延评不虚构")
	} else if !strings.Contains(why, "评估行缺") {
		t.Fatalf("延评判词应=评估行缺: %s", why)
	}
}

// O-52666 名册单源锚：dirSignalEntryTmpl 六族集=entryCondition/
// signalAlive 双消费面同册——族新增忘册=本锚红（名册平行漂移病灶免疫件）。
func TestDirSignalEntryRoster(t *testing.T) {
	want := map[string]bool{
		"dir_perp_mom": true, "perp-trend-daily": true, "mt5_dir_mom": true,
		"xsec-perp-mom-basket": true, "funding-extreme-fade": true,
		"mark-last-disloc-fade": true,
	}
	if len(dirSignalEntryTmpl) != len(want) {
		t.Fatalf("名册规模漂: got=%v want=%v", dirSignalEntryTmpl, want)
	}
	for tmpl := range want {
		if !dirSignalEntryTmpl[tmpl] {
			t.Fatalf("名册漏族 %s（漏列=落 default fundingEntryGate 结构性锁死）", tmpl)
		}
	}
	// 册外 carry/影子族不得误入（名册语义=信号续存判词非方向全集）。
	for _, tmpl := range []string{"funding-hedge", "xvenue-carry", "grid_cfd"} {
		if dirSignalEntryTmpl[tmpl] {
			t.Fatalf("册外族误入名册: %s", tmpl)
		}
	}
}

func TestVolEntryGate(t *testing.T) {
	r, ctx := frictionFixture(t)
	// 立项 APR 缺=拦（基准不虚构）；快照缺=拦。
	if ok, _ := r.volEntryGate(ctx, "BTC-USDT-261225-68000-P", 0); ok {
		t.Fatal("refAPR=0 应拦（立项基准缺）")
	}
	if ok, _ := r.volEntryGate(ctx, "BTC-USDT-261225-68000-P", 0.12); ok {
		t.Fatal("无快照应拦")
	}
	// 报价状态行 APR=0.03 <立项 0.12×0.5(0.06)→拦；更新 0.14≥0.06→放。
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,
		strike,expiry,annualized_yield,spot,raw)
		VALUES(now(),'okx','products','BTC-USDT','BTC-USDT-261225-68000-P','P',
		68000,now()+interval '30 days',0.03,88000,'{}')`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.volEntryGate(ctx, "BTC-USDT-261225-68000-P", 0.12); ok {
		t.Fatal("APR 0.03<立项×0.5 应拦（收益率塌于立项半值不卖）")
	}
	if _, err := r.pool.Exec(ctx, `UPDATE md_dcd_product SET annualized_yield=0.14
		WHERE product_id='BTC-USDT-261225-68000-P'`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.volEntryGate(ctx, "BTC-USDT-261225-68000-P", 0.12); !ok {
		t.Fatal("APR 0.14≥立项×0.5 应放")
	}
}

func TestMacroEventGate(t *testing.T) {
	r, ctx := frictionFixture(t)
	if ok, _ := r.macroEventGate(ctx); !ok {
		t.Fatal("历空/当日无件应放")
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_macro_event(event_date,kind,title,source)
		VALUES(current_date,'cpi','CPI y/y','ffcal')`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.macroEventGate(ctx); ok {
		t.Fatal("当日 CPI=爆点日应拦（全天延开）")
	}
	if _, err := r.pool.Exec(ctx, `DELETE FROM md_macro_event`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_macro_event(event_date,kind,title,source)
		VALUES(current_date-1,'fomc','FOMC','ffcal')`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.macroEventGate(ctx); !ok {
		t.Fatal("昨日事件应放")
	}
}

// macroTSIns 精确层种行 helper（event_ts=nil=未定时行；sdate=FF 原文）。
func macroTSIns(t *testing.T, ctx context.Context, r *Runner, key string, ets *time.Time, sdate string) {
	t.Helper()
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_macro_event_ts
		(event_key,kind,title,src_date,src_time,src_tz,event_ts,source)
		VALUES($1,'fomc','FOMC 利率决议',$2,'7:00pm','UTC',$3,'ffcal')`,
		key, sdate, ets); err != nil {
		t.Fatal(err)
	}
}

// macroTSOutsideTs 造「今日 UTC 且距 now>2h」的 event_ts——覆盖判定要求
// 事件日=今日 UTC；now+3h 在 21:00Z 后跨日、now-3h 在 03:00Z 前跨日，
// 按钟点选向保同日（|off|=3h 恒在 ±120min 窗外）。
func macroTSOutsideTs() time.Time {
	now := time.Now().UTC()
	off := 3 * time.Hour
	if now.Hour() >= 21 {
		off = -3 * time.Hour
	}
	return now.Add(off)
}

// O-99585 验收锚：精确窗命中拦/窗外完备覆盖放/未定时行与日粒度兜底
// fail-closed/day| 种子占位不否决精确覆盖。
func TestMacroEventGatePreciseWindow(t *testing.T) {
	r, ctx := frictionFixture(t)
	defer func() {
		r.pool.Exec(ctx, `DELETE FROM md_macro_event_ts`)
		r.pool.Exec(ctx, `DELETE FROM md_macro_event`)
	}()
	ts := macroTSOutsideTs()

	// ①窗内命中拦——event_ts=now() 恒在 ±120min 内（不判日期）
	now := time.Now().UTC()
	macroTSIns(t, ctx, r, "ffcal|t-hit", &now, now.Format("01-02-2006"))
	if ok, why := r.macroEventGate(ctx); ok || !strings.Contains(why, "精确窗") {
		t.Fatalf("窗内应拦 got ok=%v why=%s", ok, why)
	}
	r.pool.Exec(ctx, `DELETE FROM md_macro_event_ts`)

	// ②边界 ±120min——+119min 拦 / +121min 放（窗外覆盖放行或日粒度
	// 历空放行殊途同归 ok=true；跨日边缘两径皆放=确定性断言）
	edgeIn := time.Now().UTC().Add(119 * time.Minute)
	macroTSIns(t, ctx, r, "ffcal|t-e119", &edgeIn, edgeIn.Format("01-02-2006"))
	if ok, _ := r.macroEventGate(ctx); ok {
		t.Fatal("+119min 窗内应拦")
	}
	r.pool.Exec(ctx, `DELETE FROM md_macro_event_ts`)
	edgeOut := time.Now().UTC().Add(121 * time.Minute)
	macroTSIns(t, ctx, r, "ffcal|t-e121", &edgeOut, edgeOut.Format("01-02-2006"))
	if ok, _ := r.macroEventGate(ctx); !ok {
		t.Fatal("+121min 窗外应放")
	}
	r.pool.Exec(ctx, `DELETE FROM md_macro_event_ts`)

	// ③窗外+完备覆盖放——事件今日 UTC 在册且距 now 3h；日粒度同日
	// 在册亦放=精度收窄实证（旧径必拦）
	macroTSIns(t, ctx, r, "ffcal|t-out", &ts, ts.Format("01-02-2006"))
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_macro_event(event_date,kind,title,source)
		VALUES(current_date,'fomc','FOMC','seed')`); err != nil {
		t.Fatal(err)
	}
	if ok, why := r.macroEventGate(ctx); !ok || !strings.Contains(why, "窗外") {
		t.Fatalf("窗外完备覆盖应放 got ok=%v why=%s", ok, why)
	}

	// ④未定时行否决——同场景加 event_ts NULL 今日 ffcal 行→退日粒度拦
	macroTSIns(t, ctx, r, "ffcal|t-untimed",
		nil, time.Now().UTC().Format("01-02-2006"))
	if ok, _ := r.macroEventGate(ctx); ok {
		t.Fatal("未定时行在场应退日粒度拦")
	}
	r.pool.Exec(ctx, `DELETE FROM md_macro_event_ts WHERE event_key='ffcal|t-untimed'`)

	// ⑤day| 种子占位不否决——加 day|<今日> NULL 行后仍窗外放
	macroTSIns(t, ctx, r, "day|"+time.Now().UTC().Format("2006-01-02"),
		nil, time.Now().UTC().Format("2006-01-02"))
	if ok, why := r.macroEventGate(ctx); !ok || !strings.Contains(why, "窗外") {
		t.Fatalf("day| 占位不应否决精确覆盖 got ok=%v why=%s", ok, why)
	}
	r.pool.Exec(ctx, `DELETE FROM md_macro_event_ts`)

	// ⑥日粒度兜底原样——清精确层后当日行仍拦（fail-closed 不破）
	if ok, why := r.macroEventGate(ctx); ok || !strings.Contains(why, "爆点日") {
		t.Fatalf("日粒度兜底应拦 got ok=%v why=%s", ok, why)
	}
}
