package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/portfolio/evladder"
	"o/internal/store/pgstore"
)

// O-60490 验收审计五矩阵（spec 钦定）+端到端 beat 夹具。
// 口径=docs/designs/evidence-ladder-acceptance.md——段字段重建→
// Level/Suggest/NextTier 复算对拍，旗标词表钦定枚举。

func acceptCfg() evladderCfg {
	return (coreService{}).evlCfg() // 全缺省=canonical 初值
}

// accSeg 造族段 kv（与生产帧同契约——走同一 evlParseSegs 解析径）。
func accSeg(t *testing.T, note, fam string) map[string]string {
	t.Helper()
	kv, ok := evlParseSegs(note)[fam]
	if !ok {
		t.Fatalf("段解析缺族 %s: %s", fam, note)
	}
	return kv
}

// accHist notes(新→旧)→[]evlFrame——ts=frameTS-(i+1)*stepS（严格早于
// 被审帧；stepS 调帧距模拟指纹闸任意帧频——墙钟判据原料）。
func accHist(notes []string, frameTS, stepS int64) []evlFrame {
	out := make([]evlFrame, 0, len(notes))
	for i, n := range notes {
		out = append(out, evlFrame{id: int64(len(notes) - i), ts: frameTS - int64(i+1)*stepS, segs: evlParseSegs(n)})
	}
	return out
}

// ① 样本不足不得建议升档——真簿/纸面双薄时判据链不会产出升档；
// 伪造升档的段须被 mismatch 反例清单逮住。
func TestEvlAcceptThinSample(t *testing.T) {
	cfg := acceptCfg()
	fam := "strat:thin"
	// 伪造安全阳性：n=3/2 双薄却声称 lvl=3/rsug=live_small。
	fake := accSeg(t, "v=x fam="+fam+" lvl=3 act=paper rsug=live_small sug=live_small "+
		"n=3/2 w=2 wl=0.7 t=2.5 mr=0.1 nn=-1 reg=3/3 ad=30 surv=70 dead=0 frac=0.33 net=0.5 pd=0 pnet=0", fam)
	fields, in, ok := evlRecomputeFam(fake, nil, 1700000000, cfg)
	if !ok || len(fields) != 3 {
		t.Fatalf("伪造升档应三字段全异（lvl/rsug/sug）got=%v ok=%v", fields, ok)
	}
	mi, eg := evlSegFlags(in, cfg.th)
	if len(mi) != 0 {
		t.Fatalf("统计字段齐非缺输入 got=%v", mi)
	}
	for _, want := range []string{"real_thin", "paper_thin"} {
		if !strings.Contains(strings.Join(eg, ","), want) {
			t.Fatalf("eg 缺 %s: %v", want, eg)
		}
	}
	// 诚实面：同薄样本如实 L0/dormant——复算 match 且 mv=dn（永不升档）。
	honest := accSeg(t, "v=x fam="+fam+" lvl=0 act=paper rsug=dormant sug=dormant "+
		"n=3/2 w=2 wl=0.7 t=2.5 mr=0.1 nn=-1 reg=3/3 ad=30 surv=70 dead=0 frac=0.33 net=0.5 pd=0 pnet=0", fam)
	fields, _, ok = evlRecomputeFam(honest, nil, 1700000000, cfg)
	if !ok || len(fields) != 0 {
		t.Fatalf("诚实薄样本应 match got=%v ok=%v", fields, ok)
	}
}

// ② 短期盈利不得跳档——单拍强证据 raw=live_scaled 但滞回史不足，
// sug 须停 prev（hb=1 滞回拦升实证）。
func TestEvlAcceptHystBlock(t *testing.T) {
	cfg := acceptCfg()
	fam := "strat:strong"
	stat := "n=20/15 w=15 wl=0.7 t=3.0 mr=0.5 nn=-1 reg=3/3 ad=60 surv=80 dead=0 frac=0.67 net=0.4 pd=30 pnet=50"
	// 末帧：四维全过→lvl=4/raw=live_scaled；史=前帧单拍同级（帧距 10min
	// 跨度≪48h）→NextTier 拦升 sug=probe——emitted 与之同形即 match+hb。
	weakH2 := "n=20/15 w=8 wl=0.4 t=1.0 mr=0.1 nn=-1 reg=1/3 ad=20 surv=40 dead=0 frac=0.3 net=0.2 pd=20 pnet=10"
	histNotes := []string{
		"v=h1 fam=" + fam + " lvl=4 act=probe rsug=live_scaled sug=probe " + stat,
		"v=h2 fam=" + fam + " lvl=2 act=probe rsug=probe sug=probe " + weakH2,
	}
	frameTS := int64(1700000000)
	hist := accHist(histNotes, frameTS, 600)
	kv := accSeg(t, "v=f0 fam="+fam+" lvl=4 act=probe rsug=live_scaled sug=probe "+stat, fam)
	fields, _, ok := evlRecomputeFam(kv, hist, frameTS, cfg)
	if !ok || len(fields) != 0 {
		t.Fatalf("滞回拦升帧应 match got=%v ok=%v", fields, ok)
	}
	// hb 判定原料：emitted rsug(4)>sug(2)——滞回拦升成立。
	rsug, sug := evladder.TierRank(kv["rsug"]), evladder.TierRank(kv["sug"])
	if !(rsug > sug) {
		t.Fatalf("hb 原料 rsug>sug 不成立 %d>%d", rsug, sug)
	}
	// 对照：若 emitted 撒谎 sug=live_scaled（跳档）→sug 字段 mismatch。
	lied := accSeg(t, "v=f0 fam="+fam+" lvl=4 act=probe rsug=live_scaled sug=live_scaled "+stat, fam)
	fields, _, _ = evlRecomputeFam(lied, hist, frameTS, cfg)
	if len(fields) != 1 || fields[0] != "sug" {
		t.Fatalf("跳档伪造应仅 sug 异 got=%v", fields)
	}
}

// ③ 缺成本/缺regime 覆盖=缺输入如实标——禁安全阳性（伪造 lvl=4 必被
// mismatch 逮；诚实 lvl=2 带 cost_nan+regime_thin 旗标 match）。
func TestEvlAcceptMissingInput(t *testing.T) {
	cfg := acceptCfg()
	fam := "strat:gaps"
	stat := "n=15/10 w=10 wl=0.6 t=2.0 mr=0.3 nn=-1 reg=1/3 ad=30 surv=80 dead=0 frac=0.5 net=nan pd=25 pnet=40"
	honest := accSeg(t, "v=x fam="+fam+" lvl=2 act=paper rsug=probe sug=probe "+stat, fam)
	fields, in, ok := evlRecomputeFam(honest, nil, 1700000000, cfg)
	if !ok || len(fields) != 0 {
		t.Fatalf("诚实缺输入帧应 match got=%v ok=%v", fields, ok)
	}
	mi, eg := evlSegFlags(in, cfg.th)
	if !strings.Contains(strings.Join(mi, ","), "cost_nan") {
		t.Fatalf("net=nan 应产 cost_nan got=%v", mi)
	}
	if !strings.Contains(strings.Join(eg, ","), "regime_thin") {
		t.Fatalf("reg=1/3 应产 regime_thin got=%v", eg)
	}
	fake := accSeg(t, "v=x fam="+fam+" lvl=4 act=paper rsug=live_scaled sug=live_scaled "+stat, fam)
	fields, _, _ = evlRecomputeFam(fake, nil, 1700000000, cfg)
	if len(fields) == 0 {
		t.Fatal("缺输入伪造安全阳性未被逮")
	}
}

// ④ 降档触发比升档敏感——raw<prev 单拍直通（零滞回确认）；同构升档
// 则须连续拍数——不对称性在案。
func TestEvlAcceptDowngradeSensitive(t *testing.T) {
	cfg := acceptCfg()
	fam := "bot:okx:X-USDT"
	stat := "n=12/8 w=4 wl=0.2 t=-1.0 mr=-0.1 nn=-1 reg=2/3 ad=30 surv=80 dead=0 frac=0.5 net=-0.2 pd=30 pnet=20"
	// 前帧 sug=live_small；末帧证据变坏→raw=paper（L3 但成本封顶）→
	// 降档直通 sug=paper 单拍生效。
	frameTS := int64(1700000000)
	hist := accHist([]string{
		"v=h1 fam=" + fam + " lvl=4 act=live_small rsug=live_small sug=live_small " + stat,
	}, frameTS, 600)
	kv := accSeg(t, "v=f0 fam="+fam+" lvl=3 act=live_small rsug=paper sug=paper "+stat, fam)
	fields, _, ok := evlRecomputeFam(kv, hist, frameTS, cfg)
	if !ok || len(fields) != 0 {
		t.Fatalf("降档直通帧应 match got=%v ok=%v", fields, ok)
	}
	// 不对称对照：同史上升方向——raw=live_scaled>prev=live_small，
	// 前帧 rsug=live_small<live_scaled→连断 span=0→滞回拦升
	// sug=live_small（emitted 同形=match；跳档版另见②）。
	kvUp := accSeg(t, "v=f0 fam="+fam+" lvl=4 act=live_small rsug=live_scaled sug=live_small "+
		"n=12/8 w=9 wl=0.7 t=3.0 mr=0.5 nn=-1 reg=3/3 ad=60 surv=80 dead=0 frac=0.67 net=0.9 pd=30 pnet=20", fam)
	fields, _, ok = evlRecomputeFam(kvUp, hist, frameTS, cfg)
	if !ok || len(fields) != 0 {
		t.Fatalf("升档滞回拦帧应 match got=%v ok=%v", fields, ok)
	}
}

// ⑤ 滞回期重复建议不抖动——raw 在 paper/live_small 间震荡而 sug 稳
// paper；三帧全 match+末帧 hb=1。
func TestEvlAcceptNoJitter(t *testing.T) {
	cfg := acceptCfg()
	fam := "strat:osc"
	strong := "n=20/15 w=15 wl=0.7 t=3.0 mr=0.5 nn=-1 reg=3/3 ad=60 surv=80 dead=0 frac=0.67 net=0.4 pd=30 pnet=50"
	// raw 震荡：f0/f1 强证据 raw=live_scaled，f2 弱证据 raw=paper——
	// 滞回使 sug 三帧全稳 paper（无史 f2 直通 raw=paper）。
	weak := "n=0/0 w=0 wl=nan t=nan mr=nan nn=0 reg=2/3 ad=6 surv=7 dead=0 frac=0.07 net=-0.001 pd=15 pnet=5"
	notes := []string{ // 新→旧
		"v=f0 fam=" + fam + " lvl=4 act=paper rsug=live_scaled sug=paper " + strong,
		"v=f1 fam=" + fam + " lvl=4 act=paper rsug=live_scaled sug=paper " + strong,
		"v=f2 fam=" + fam + " lvl=1 act=paper rsug=paper sug=paper " + weak,
	}
	// f0 复算：raw=4，史 f1 rsug=4 合格（帧距 1h→span=1h<48h 拦）、
	// f2 rsug=1<4 断→prev=f1.sug=1→sug=paper；f1 同构；f2 无史直通。
	frameBase := int64(1700000000)
	for i, note := range notes {
		kv := accSeg(t, note, fam)
		frameTS := frameBase - int64(i)*3600
		hist := accHist(notes[i+1:], frameTS, 600)
		fields, _, ok := evlRecomputeFam(kv, hist, frameTS, cfg)
		if !ok || len(fields) != 0 {
			t.Fatalf("帧%d 滞回稳态应 match got=%v ok=%v", i, fields, ok)
		}
	}
	// 末帧 hb 原料：rsug=live_scaled(4)>sug=paper(1)——拦升在案。
	kv := accSeg(t, notes[0], fam)
	if evladder.TierRank(kv["rsug"]) <= evladder.TierRank(kv["sug"]) {
		t.Fatalf("滞回拦升原料不成立: %s", notes[0])
	}
}

// ⑥ O-70500 墙钟裁定验收——同建议连续 3 帧跨 20min 不得升档；
//
//	跨 50h 得升。帧距任意（指纹闸驱动非定拍）——判据=首末帧
//	墙钟跨度非拍数。
func TestEvlHistOfWallClock(t *testing.T) {
	cfg := acceptCfg()
	fam := "strat:wc"
	stat := "n=20/15 w=15 wl=0.7 t=3.0 mr=0.5 nn=-1 reg=3/3 ad=60 surv=80 dead=0 frac=0.67 net=0.4 pd=30 pnet=50"
	strong := "v=h fam=" + fam + " lvl=4 act=probe rsug=live_scaled sug=probe " + stat
	frameTS := int64(1700000000)
	// 案a：3 连续同级建议帧、帧距 10min（首末跨 20min）→span<48h 拦升。
	notes20m := []string{strong, strong, strong}
	prev, hold := evlHistOf(accHist(notes20m, frameTS, 600), fam,
		evladder.TierLiveScaled, frameTS, cfg.th)
	if sug := evladder.NextTier(prev, evladder.TierLiveScaled, hold, cfg.th); sug != prev {
		t.Fatalf("20min span want hold prev=%d got sug=%d hold=%+v", prev, sug, hold)
	}
	if hold.Frames < 3 {
		t.Fatalf("注记位连拍数应≥3 got=%d", hold.Frames)
	}
	// 案b：同 3 帧跨 50h（帧距 25h——稀疏帧同样判墙钟）→span≥48h 放行。
	notes50h := []string{strong, strong, strong}
	prev, hold = evlHistOf(accHist(notes50h, frameTS, 25*3600), fam,
		evladder.TierLiveScaled, frameTS, cfg.th)
	if sug := evladder.NextTier(prev, evladder.TierLiveScaled, hold, cfg.th); sug != evladder.TierLiveScaled {
		t.Fatalf("50h span want upgrade got sug=%d hold=%+v", sug, hold)
	}
	// 案c：连断即断——中帧 rsug 跌破目标档，首末跨度再大也不升。
	weak := "v=h fam=" + fam + " lvl=2 act=probe rsug=probe sug=probe " +
		"n=20/15 w=8 wl=0.4 t=1.0 mr=0.1 nn=-1 reg=1/3 ad=20 surv=40 dead=0 frac=0.3 net=0.2 pd=20 pnet=10"
	notesBreak := []string{strong, weak, strong}
	prev, hold = evlHistOf(accHist(notesBreak, frameTS, 30*3600), fam,
		evladder.TierLiveScaled, frameTS, cfg.th)
	if sug := evladder.NextTier(prev, evladder.TierLiveScaled, hold, cfg.th); sug != prev {
		t.Fatalf("streak break want hold prev=%d got sug=%d hold=%+v", prev, sug, hold)
	}
}

// 端到端 beat——落 ops_event 帧史+枚举源，跑 evlAcceptBeat 出
// evl_accept 量表行；断言聚合头/族段/verdict/同纹抑报。
func TestEvlAcceptBeatSmoke(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE ticket IN ('evidence_ladder','evl_accept')`,
		`DELETE FROM fin_bot_order`, `DELETE FROM fin_strategy`, `DELETE FROM fin_holding`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// 枚举源：launched bot（key=bot:okx:BTC-USDT act=live_small 同生产）。
	day0 := time.Now().UTC()
	if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES(NULL,'okx','BTC-USDT','EVLALGO','grid','{}','launched',$1)`, day0.AddDate(0, 0, -15)); err != nil {
		t.Fatal(err)
	}
	// 诚实帧史三行（bot L2 成本封顶 paper；strat:ghost 枚举外=stale）。
	botSeg := "fam=bot:okx:BTC-USDT lvl=2 act=live_small rsug=paper sug=paper " +
		"n=13/13 w=7 wl=0.3 t=-0.7 mr=-0.005 nn=-1 reg=2/3 ad=12 surv=12 dead=0 frac=0.13 net=-0.005 pd=0 pnet=0"
	ghostSeg := "fam=strat:ghost lvl=1 act=paper rsug=paper sug=paper " +
		"n=0/0 w=0 wl=nan t=nan mr=nan nn=0 reg=2/3 ad=6 surv=7 dead=0 frac=0.07 net=-0.001 pd=15 pnet=5"
	for i := 2; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('探测席','量表','evidence_ladder',$1)`,
			"v=f"+string(rune('0'+i))+" "+botSeg+" | "+ghostSeg); err != nil {
			t.Fatal(err)
		}
	}
	svc := coreService{pool: pool}
	svc.evlAcceptBeat(ctx)
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='evl_accept' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("无审计行: %v", err)
	}
	t.Logf("审计帧样例: %s", note)
	for _, seg := range []string{
		"frames=", "fams=", "hit=", "verdict=clean", "stale=1",
		"fam=bot:okx:BTC-USDT hit=3/3 rc=match", "mv=dn",
		"fam=strat:ghost", "mi=fam_stale",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("审计帧缺段 %q:\n%s", seg, note)
		}
	}
	// 旗标面：bot 如实 eg（surv_thin/frac_thin/stat_thin/cost_neg）。
	segs := evlParseSegs(note)
	for _, want := range []string{"surv_thin", "frac_thin", "stat_thin", "cost_neg"} {
		if !strings.Contains(segs["bot:okx:BTC-USDT"]["eg"], want) {
			t.Fatalf("bot eg 缺 %s: %s", want, segs["bot:okx:BTC-USDT"]["eg"])
		}
	}
	// 伪造帧入史→verdict=fail:mismatch+反例清单。
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','量表','evidence_ladder',$1)`,
		"v=f9 fam=bot:okx:BTC-USDT lvl=4 act=live_small rsug=live_scaled sug=live_scaled "+
			"n=13/13 w=7 wl=0.3 t=-0.7 mr=-0.005 nn=-1 reg=2/3 ad=12 surv=12 dead=0 frac=0.13 net=-0.005 pd=0 pnet=0 | "+ghostSeg); err != nil {
		t.Fatal(err)
	}
	svc.evlAcceptBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='evl_accept' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	for _, seg := range []string{"verdict=fail:mismatch", "cx=bot:okx:BTC-USDT:lvl,rsug,sug@0"} {
		if !strings.Contains(note, seg) {
			t.Fatalf("伪造帧审计缺段 %q:\n%s", seg, note)
		}
	}
	// 枚举在场缺帧→fam_absent 入 mi 且 verdict 含 absent。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES(NULL,'okx','ETH-USDT','EVLALGO2','grid','{}','launched',$1)`, day0.AddDate(0, 0, -5)); err != nil {
		t.Fatal(err)
	}
	svc.evlAcceptBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='evl_accept' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	for _, seg := range []string{"fam=bot:okx:ETH-USDT", "mi=fam_absent", "absent=1", "fail:mismatch,absent"} {
		if !strings.Contains(note, seg) {
			t.Fatalf("absent 面审计缺段 %q:\n%s", seg, note)
		}
	}
	// 枚举读败禁假 clean（复审#60713）——断 bot 源表→evlSubjects 联合
	// 查询败→verdict 必含 enum_error（absent/stale 不可知禁按零计）。
	// 断 fin_bot_order 非 fin_strategy：search_path 有 public 回落，
	// strat/holding 在 public 有备份表会静默续跑，bot_order public 无。
	if _, err := pool.Exec(ctx, `ALTER TABLE fin_bot_order RENAME TO fin_bot_order_x`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `ALTER TABLE fin_bot_order_x RENAME TO fin_bot_order`)
	}()
	svc.evlAcceptBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='evl_accept' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "verdict=fail") || !strings.Contains(note, "enum_error") {
		t.Fatalf("枚举读败 verdict 非 fail:enum_error:\n%s", note)
	}
}
