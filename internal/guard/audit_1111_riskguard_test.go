// audit_1111_riskguard_test.go —— 审计/风控哨戒回归锚（audit/1111-riskguard 修复转绿落库）：
// 断言正确语义——修复落库后自然转绿，门转正为回归锚。
package guard

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ③ 哨戒事实面 venue 盲读：O-70650 后 delta_drift 判据=腿量基量差分
// （driftqty.go——价格/基差结构性零入量，md_ticks 盲读面整体消失）；
// legBaseQty 只产 base 币量不读价——sim 夹具 tick 无消费面。bagUSD 的
// md_ticks 分支 WHERE inst_id=$1 无 venue 谓词仍在：演习夹具 venue='sim'
// 行以真实 inst_id 播种（产线 2026-11-10 05:41 实发同款），新陈期内假价
// 喂尘估值。risk.dcdExposureUSD 已显滤 venue<>'sim' 而对拍件未滤=
// 跨包口径漂移。正确语义=产线事实读面显式拒 'sim' 域。
func TestAuditNotionalNowSimVenueBlind(t *testing.T) {
	ctx, w, _ := setup(t)
	// ctVal 假件直挂（不引 seedFacts 的 okx tick——保 sim 行为唯一价源）。
	w.AttachCtVal(func(_ctx context.Context, _, _ string) (float64, bool) { return 0.01, true })
	// 仅夹具域有该 inst 的新 tick（无产线行）——守卫不应读到任何价。
	for _, inst := range []string{"BTC-USDT-SWAP", "BTC-USDT"} {
		if _, err := w.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
			VALUES(now(),'sim',$1,6468)
			ON CONFLICT(venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`, inst); err != nil {
			t.Fatal(err)
		}
	}
	// 腿量基量径：contract 腿 sz×ctVal 出 base 量——全程零价读，
	// sim tick 即便在册也无从污染（结构性免疫非读面过滤）。
	q, ok := w.legBaseQty(ctx, leg{inst: "BTC-USDT-SWAP", venue: "okx", sz: 1, szUnit: "contract"})
	if !ok || q != 0.01 {
		t.Fatalf("legBaseQty contract=sz×ctVal 应 0.01: got %v ok=%v", q, ok)
	}
	if v := w.bagUSD(ctx, "BTC", 1); v != 0 {
		t.Fatalf("bagUSD 消费 venue='sim' 夹具价→袋估值 %v——当 0（估值缺席跳尘）", v)
	}
}

// ④ equity-caliber-multi-consumer-drift 判例回潮（KB 钦定）：T-0264 要求
// dd 硬线与 riskGate 权益判据同源币量本位读面（trading+funding+earn 停泊
// 三分量——USD 折算价噪结构性出局）。O-70660 驳回#83781 业主裁决：
// dd=成本本位 proxy（okxQtyProxy——全币种向量×成本结转，换仓不动无假
// 回撤），riskGate 分母=稳定币量（okxStableQtyNAV）——两挂点异闭包是
// 裁决语义；停泊态 trading≈0→dd_no_base 空转、户间划转=假回撤误触全平
// +kill_switch（钱径级）仍由三分量聚合根治。
// 免疫面在 cmd/core 接线层，源码级断言两挂点各委托正确判据闭包。
func TestAuditDdEquityCaliberParity(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	src, err := os.ReadFile(filepath.Join(root, "cmd/core/venue_readers.go"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	// O-70660 驳回#83781 裁决（Q1=B）：dd 硬线=成本本位 proxy
	// （okxQtyProxy——全币种向量×成本结转），riskGate okx 分母=
	// 稳定币量（okxStableQtyNAV）——两挂点异闭包是裁决语义非口径
	// 漂移；判据实体都须委托 venue_qty.go 币量本位读面。
	closureBody := func(name string) string {
		for _, mark := range []string{name + " := func", "var " + name + " = func"} {
			if i := strings.Index(s, mark); i >= 0 {
				body := s[i:]
				if j := strings.Index(body, "\n\t}"); j >= 0 { // 闭包收束于一缩进 `}`——禁窗口越界误吃后续闭包
					return body[:j]
				}
			}
		}
		return ""
	}
	// dd 挂点闭包→okxQtyProxy 委托。
	attach := strings.Index(s, "wd.AttachEquity(")
	if attach < 0 {
		t.Fatal("AttachEquity 挂点缺席")
	}
	seg := s[attach:]
	end := strings.Index(seg, ")")
	ddName := strings.TrimSpace(seg[len("wd.AttachEquity("):end])
	if def := closureBody(ddName); !strings.Contains(def, "okxQtyProxy") {
		t.Fatalf("AttachEquity 挂 %s=非 proxy 判据闭包（无 okxQtyProxy 委托）——dd 硬线未走成本本位判据", ddName)
	}
	// riskGate okx 支→okxStable 变体闭包→okxStableQtyNAV 委托。
	if !strings.Contains(s, `venue == "okx"`) || !strings.Contains(s, "okxStable(ctx)") {
		t.Fatal("riskGate okx 支未走稳定币量闭包")
	}
	if def := closureBody("okxStable"); !strings.Contains(def, "okxStableQtyNAV") {
		t.Fatal("okxStable 闭包无 okxStableQtyNAV 委托——riskGate 分母未走稳定币量")
	}
	// 判据实体=venue_qty.go——向量读面+成本引擎+proxy/stable 双标量+
	// 三分量聚合（fundSaveBalances 原币量）+在途挂账回加（fin_transit_hold）。
	qtySrc, err := os.ReadFile(filepath.Join(root, "cmd/core/venue_qty.go"))
	if err != nil {
		t.Fatal(err)
	}
	qs := string(qtySrc)
	for _, want := range []string{"okxQtyNAV", "spotCostBasis", "okxQtyProxy", "okxStableQtyNAV",
		"fundSaveBalances", "fin_transit_hold", "stableCcyNAV"} {
		if !strings.Contains(qs, want) {
			t.Fatalf("venue_qty.go 缺 %s——币量本位判据面不完整", want)
		}
	}
}
