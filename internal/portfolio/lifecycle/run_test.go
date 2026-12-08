package lifecycle

import (
	"testing"

	"o/internal/platform/execfam"
)

// TestFundingGateTemplateDomain T-0202 桩锚：dcd_call 跳 funding 闸
// （模板域错配=全谱 live 零开仓根治）；funding-hedge 系照判。
// T-0392：族属判据=execfam 册同源（本地册已删）；O-79253：
// funding_flip 平闸适用族=纯收租命题，dir 方向族显式排除。
func TestFundingGateTemplateDomain(t *testing.T) {
	if execfam.FundingFlip("dcd_call") || execfam.FundingFlip("dir_perp_mom") || execfam.FundingFlip("perp_quarter_spread") {
		t.Fatal("dcd/dir/basis 不入 funding_flip 硬平域")
	}
	if !execfam.FundingFlip("funding-hedge") || !execfam.FundingFlip("xvenue-carry") {
		t.Fatal("funding-hedge/xvenue-carry 入 funding_flip 硬平域")
	}
}
