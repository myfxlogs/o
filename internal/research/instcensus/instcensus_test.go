package instcensus

import (
	"testing"
)

// augustFixture 8 月窗回放夹具（O-60810 验收钦定——XAAPL 系为阳性）：
// 实证锚=live /public/instruments 实拍 listTime：XAAPL-USDT 现货
// 2026-07-16 上架、XIAOMI-USDT-SWAP 2026-08-12、XAAPL-USDC 2026-09-18
// （USDC 键域不入 USDT 普查面——族由 USDT 孪生覆盖）；名册=接触面
// 在册集（XIAOMI/XTSLA 有策略实证在册，AAPL/XAAPL 名册盲）。
func augustFixture() (map[string]bool, map[string]bool, map[string]string) {
	sw := map[string]bool{
		"BTC-USDT-SWAP": true, "ETH-USDT-SWAP": true, "XAU-USDT-SWAP": true,
		"AAPL-USDT-SWAP": true, "XIAOMI-USDT-SWAP": true, "TSLA-USDT-SWAP": true,
		"NEWCOIN-USDT-SWAP": true,
	}
	sp := map[string]bool{
		"BTC-USDT": true, "ETH-USDT": true, "XAU-USDT": true,
		"XAAPL-USDT": true, "XIAOMI-USDT": true, "NEWCOIN-USDT": true,
	}
	cats := map[string]string{
		"BTC-USDT-SWAP": "1", "ETH-USDT-SWAP": "1", "XAU-USDT-SWAP": "4",
		"AAPL-USDT-SWAP": "3", "XIAOMI-USDT-SWAP": "3", "TSLA-USDT-SWAP": "3",
		"NEWCOIN-USDT-SWAP": "1",
		"BTC-USDT":          "1", "ETH-USDT": "1", "XAU-USDT": "4",
		"XAAPL-USDT": "3", "XIAOMI-USDT": "3", "NEWCOIN-USDT": "1",
	}
	return sw, sp, cats
}

// augustRegistry 8 月窗名册——在册=有策略接触的 base（XIAOMI/XTSLA
// 在册实证；AAPL/XAAPL/NEWCOIN 名册盲候选）。
func augustRegistry() map[string]bool {
	return map[string]bool{"BTC": true, "ETH": true, "XAU": true, "XIAOMI": true, "XTSLA": true}
}

func framesByBase(frames []frame) map[string]frame {
	out := map[string]frame{}
	for _, f := range frames {
		out[f.base] = f
	}
	return out
}

// TestReplayAugustWindow 8 月窗普查必出升件——XAAPL 系阳性夹具：
// 名册盲 equity 族（AAPL/XAAPL cat=3）必落 venue_inst_newclass 档
// t2，名册盲 crypto（NEWCOIN cat=1）落 venue_inst_new 档 t1；
// 在册面（BTC/ETH/XAU/XIAOMI/XTSLA）零帧。
func TestReplayAugustWindow(t *testing.T) {
	sw, sp, cats := augustFixture()
	census := buildCensus(sw, sp, cats)
	frames := planFrames(census, augustRegistry(), nil)
	by := framesByBase(frames)

	for _, b := range []string{"AAPL", "XAAPL"} {
		f, ok := by[b]
		if !ok {
			t.Fatalf("8月窗普查缺 %s 升件帧——阳性夹具必出", b)
		}
		if f.class != "stock_token" || f.tier != tierNewClass {
			t.Fatalf("%s class=%s tier=%d——应 stock_token/t2", b, f.class, f.tier)
		}
	}
	if f := by["NEWCOIN"]; f.class != "crypto" || f.tier != tierKnown {
		t.Fatalf("NEWCOIN class=%s tier=%d——应 crypto/t1", f.class, f.tier)
	}
	for _, b := range []string{"BTC", "ETH", "XAU", "XIAOMI", "XTSLA"} {
		if _, ok := by[b]; ok {
			t.Fatalf("在册 base %s 不应出帧", b)
		}
	}
	// 确定性序：tier 降序在前。
	if frames[0].tier != tierNewClass {
		t.Fatalf("帧序首帧 tier=%d——新资产类应先落", frames[0].tier)
	}
}

// TestReplayIdempotentZeroDup 现状窗幂等零重复——同输入+reported 档
// 已齐=零帧（同 inst 一帧钉死）。
func TestReplayIdempotentZeroDup(t *testing.T) {
	sw, sp, cats := augustFixture()
	census := buildCensus(sw, sp, cats)
	reported := map[string]int{
		"okx:AAPL": 2, "okx:XAAPL": 2, "okx:NEWCOIN": 1, "okx:TSLA": 2,
	}
	frames := planFrames(census, augustRegistry(), reported)
	if len(frames) != 0 {
		t.Fatalf("幂等窗仍产 %d 帧——应零重复", len(frames))
	}
}

// TestReplayFlatWindow 横盘窗零事件——名册全覆盖=零帧。
func TestReplayFlatWindow(t *testing.T) {
	sw, sp, cats := augustFixture()
	census := buildCensus(sw, sp, cats)
	reg := map[string]bool{}
	for b := range census {
		reg[b] = true
	}
	if frames := planFrames(census, reg, nil); len(frames) != 0 {
		t.Fatalf("横盘窗产 %d 帧——应零事件", len(frames))
	}
}

// TestTierUpContinuation 升档续帧——同 base 已报 t1（彼时 cat=1 视作
// crypto）后 venue 目录类目翻 3（或 X 互证新生）→ t2 续帧；降档不续。
func TestTierUpContinuation(t *testing.T) {
	sw, sp, cats := augustFixture()
	census := buildCensus(sw, sp, cats)
	reported := map[string]int{"okx:AAPL": 1, "okx:XAAPL": 2, "okx:NEWCOIN": 1}
	frames := planFrames(census, augustRegistry(), reported)
	by := framesByBase(frames)
	if f, ok := by["AAPL"]; !ok || f.tier != tierNewClass {
		t.Fatalf("AAPL 升档续帧缺失——reported t1→现 t2 应续帧")
	}
	if _, ok := by["XAAPL"]; ok {
		t.Fatalf("XAAPL reported t2 同档不应续帧")
	}
	if _, ok := by["NEWCOIN"]; ok {
		t.Fatalf("NEWCOIN reported t1 同档不应续帧")
	}
}

func TestAssetClass(t *testing.T) {
	cases := []struct {
		cats map[string]bool
		want string
	}{
		{map[string]bool{"1": true}, "crypto"},
		{map[string]bool{}, "crypto"},
		{map[string]bool{"3": true}, "stock_token"},
		{map[string]bool{"4": true}, "commodity"},
		{map[string]bool{"7": true}, "cat_7"},
		{map[string]bool{"3": true, "1": true}, "stock_token"},
		{map[string]bool{"4": true, "7": true}, "cat_7"}, // 未识类优先于已识商品——升档向 fail-safe
	}
	for _, c := range cases {
		if got := assetClass(c.cats); got != c.want {
			t.Fatalf("assetClass%v=%s 应 %s", c.cats, got, c.want)
		}
	}
}

func TestBaseOf(t *testing.T) {
	cases := map[string]string{
		"BTC-USDT-SWAP":        "BTC",
		"BTC-USDT":             "BTC",
		"BTC-USD_261226":       "BTC",
		"XAUT-USDG-261028-1-P": "XAUT",
		"BTCUSD":               "BTCUSD",
		"ETH-EUR":              "ETH",
	}
	for in, want := range cases {
		if got := baseOf(in); got != want {
			t.Fatalf("baseOf(%q)=%s 应 %s", in, got, want)
		}
	}
}

// TestDigestBases O-69200 digest note bases= 串抽取——reportedTiers
// 双轨幂等的解析面：bases= token 至首空白止，detail=/fps= 段不参与。
func TestDigestBases(t *testing.T) {
	note := "vcen-digest venue=okx tier=t2 n=3 bases=XRIVN,XRIOT,XNEAR " +
		"detail=XRIVN:stock_token:XRIOT-USDT|XRIOT:stock_token:XRIOT-USDT " +
		"fps=vcen:okx:XRIVN:t2;vcen:okx:XRIOT:t2 fp=vcend:20261205T0630:t2:n3"
	got := digestBases(note)
	want := []string{"XRIVN", "XRIOT", "XNEAR"}
	if len(got) != len(want) {
		t.Fatalf("digestBases=%v 应 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("digestBases[%d]=%s 应 %s", i, got[i], want[i])
		}
	}
	if got := digestBases("vcen okx base=BTC class=crypto tier=t1 insts=BTC-USDT fp=vcen:okx:BTC:t1"); got != nil {
		t.Fatalf("per-base note 不应误抽 bases= got=%v", got)
	}
}
