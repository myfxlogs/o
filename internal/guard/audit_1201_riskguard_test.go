// audit_1201_riskguard_test.go —— 审计/风控哨戒(八巡) RED 锚。
// 断言正确语义——修复落库后自然转绿。
package guard

import (
	"context"
	"os"
	"strings"
	"testing"
)

// auditRedGate1201 审计 RED 门（判例 e8775b87c 形）——默认 skip 过全谱戳；
// 修复期显跑: AUDIT_RED=1 go test ./internal/guard -run TestAuditDatedFut
func auditRedGate1201(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

// datedFUT 平仓腿 sizer 分派量纲锚：sizedCloseLegs 对合约乐器须走
// ContractPos(合约净持仓张数)——现行分派 IsCfdProtoVenue||IsSwapInst
// (-SWAP 尾)把 datedFUT(BTC-USD-270326 等 -YYMMDD 尾乐器)漏进
// SpotAvailBal=SpotAvailBal("BTC")现货币余(语义错配:期货腿平仓量须
// 合约持仓非现货余额);且 LotSz 同病 instType=SPOT 查 FUTURES 乐器=
// instruments 空读败→整单 fail-closed 锁死=基差仓永远不能平(敞口失控)。
// 产线实证族谱:BTC-USD-270326 基差仓 #61-73 在案,basis 格钻件日跑——
// 毕业即入杀域。正确语义=合约类乐器(SWAP∪datedFUT∪期权外衍生品)
// 分派 ContractPos+instType FUTURES。
type recSizer struct {
	spotCalls     []string
	contractCalls []string
}

func (r *recSizer) SpotAvailBal(ctx context.Context, instID string) (float64, error) {
	r.spotCalls = append(r.spotCalls, instID)
	return 1e9, nil
}
func (r *recSizer) ContractPos(ctx context.Context, instID string) (float64, error) {
	r.contractCalls = append(r.contractCalls, instID)
	return 1e9, nil
}
func (r *recSizer) LotSz(ctx context.Context, instID string) (float64, error) {
	return 0.0001, nil
}

func TestAuditDatedFutCloseSizerRoute(t *testing.T) {
	auditRedGate1201(t)
	ctx, w, _ := setup(t)
	rs := &recSizer{}
	w.AttachVenueSizer("okx", rs)
	cls := [2]CloseLeg{
		{Venue: "okx", InstID: "BTC-USD-270326", Side: "buy", Sz: 19.325, SzKnown: true},
		{Venue: "okx", InstID: "BTC-USDT", Side: "sell", Sz: 0.019, SzKnown: true},
	}
	if _, _, ok := w.sizedCloseLegs(ctx, cls); !ok {
		t.Fatal("sizedCloseLegs 对齐败——测试前提取缔")
	}
	for _, inst := range rs.spotCalls {
		if strings.HasSuffix(inst, "-SWAP") || isDatedFutInst(inst) {
			t.Fatalf("合约乐器 %s 误派 SpotAvailBal(现货币余)——datedFUT/SWAP 平仓量须 ContractPos 合约净持仓;现派路径下 LotSz 同以 instType=SPOT 查 FUTURES=读败锁死永不能平", inst)
		}
	}
	var futRouted bool
	for _, inst := range rs.contractCalls {
		if inst == "BTC-USD-270326" {
			futRouted = true
		}
	}
	if !futRouted {
		t.Fatalf("datedFUT 腿 BTC-USD-270326 未经 ContractPos 现读(spot 误派集=%v)——合约腿平仓量语义错配", rs.spotCalls)
	}
}

// isDatedFutInst datedFUT 乐器形判(-YYMMDD 尾——BTC-USD-270326/BTC-USDT-261227 谱)。
func isDatedFutInst(inst string) bool {
	parts := strings.Split(inst, "-")
	if len(parts) != 3 {
		return false
	}
	tail := parts[2]
	if len(tail) != 6 {
		return false
	}
	for _, c := range tail {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
