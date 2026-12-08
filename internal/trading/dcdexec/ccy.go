// ccy.go —— O-70630 dcd 开仓币本位参数化件：notionalSz 单位裁定+
// 币种分类/摆渡容差（自 dcdexec.go 拆出=check-lines 棘轮）。
//
// 背景：venue quote 三参 notionalSz=锁仓币额（币本位非 USD 值——
// BTC-USDT-261225-95000-C 实证 notionalSz=0.0207=BTC 量）。旧径
// Sz(NotionalUSD) 把 USD 名义当 BTC 额传=~4.7 万倍超额病灶。
package dcdexec

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// usdStableCcy USD 计价稳定币闭集（notionalCcy∈集=NotionalUSD 原义
// 直通零漂移；crypto 锁仓币=须 spot 折算——集外一律折算径）。
func usdStableCcy(ccy string) bool {
	switch ccy {
	case "USDT", "USDC", "USD", "USDG", "RLUSD", "FDUSD", "DAI", "USDP",
		"TUSD", "USDD", "PYUSD", "USDE", "USD1", "BFUSD":
		return true
	}
	return false
}

// cryptoNotionalCcy crypto 锁仓币判（非 USD 稳定币=折算+摆渡币种化
// 径——BTC/ETH/XAUT 等 notionalCcy 实谱在案）。
func cryptoNotionalCcy(ccy string) bool { return !usdStableCcy(ccy) }

// resolveNotionalSz venue 名义额串裁定（O-70630）：spec.NotionalSz
// 显式给=直通（tier2 BTC 臂按候选新鲜 spot 预折）；空=USD 稳定币
// 锁仓币取 NotionalUSD 原义，crypto 锁仓币按产品快照 spot 折算
// USD/spot 截 8dp（缺 spot/非正 fail-closed 不臆造）。
// O-70630E 脱耦：显式 sz 按 wantUSD（riskcap 前名义）锚定——
// rc.Eff<Want 缩水时 sz 须按 Eff/Want 比例重算截 8dp，否则 venue
// 实单=缩水前币额>批准/泊账额=帽越单（f_active 配键激活即触发，
// 复审残欠#85213 修向=比例重算∨拒——取比例重算与空 sz 径部署
// Eff 语义一致）。重算截零=fail-closed 不部署零名义单。
func resolveNotionalSz(ctx context.Context, pool *pgxpool.Pool, spec Spec, notionalCcy string, wantUSD float64) (string, error) {
	if spec.NotionalSz != "" {
		if wantUSD > 0 && spec.NotionalUSD < wantUSD {
			base, err := parseNotionalSz(spec.NotionalSz)
			if err != nil {
				return "", err
			}
			sz := math.Trunc(base*spec.NotionalUSD/wantUSD*1e8) / 1e8
			if sz <= 0 {
				return "", fmt.Errorf("dcd riskcap 缩水后名义额截零 fail-closed fam=%s", spec.Template)
			}
			return Sz(sz), nil
		}
		return spec.NotionalSz, nil
	}
	if usdStableCcy(notionalCcy) {
		return Sz(spec.NotionalUSD), nil
	}
	var spot float64
	if err := pool.QueryRow(ctx, `SELECT spot::float8 FROM md_dcd_product
		WHERE product_id=$1 AND spot IS NOT NULL ORDER BY ts DESC LIMIT 1`,
		spec.InstID).Scan(&spot); err != nil || spot <= 0 {
		return "", fmt.Errorf("dcd crypto 锁仓币 notionalSz 折算缺 spot fail-closed (%s)", notionalCcy)
	}
	return Sz(math.Trunc(spec.NotionalUSD/spot*1e8) / 1e8), nil
}

// parseNotionalSz 名义额串→float（摆渡/确认闸币本位算术原料——
// 非正/解析败 fail-closed）。
func parseNotionalSz(notionalSz string) (float64, error) {
	need, err := strconv.ParseFloat(notionalSz, 64)
	if err != nil || need <= 0 {
		return 0, fmt.Errorf("dcd notionalSz 解析败 fail-closed %q: %v", notionalSz, err)
	}
	return need, nil
}

// ferryTriggerEps 摆渡触发容差（币种化）：USD 稳定币=0（strict
// deficit>0 原义零漂移——O-70570 浮点尘埃链语义不动）；crypto=1e-9
// ——venue 8dp 精度（1e-8）之下只吸 float 噪声不吞真短欠（avail/sz
// 皆 8dp 对齐时差<1e-8 即等值）。
func ferryTriggerEps(ccy string) float64 {
	if cryptoNotionalCcy(ccy) {
		return 1e-9
	}
	return 0
}

// ferryBufferAmt 摆渡额顶高缓冲（币种化）：USD 稳定币=0.01 原值；
// crypto=1e-8——恰一档 venue 8dp 单位，fmtAmt floor 不吞缓冲且
// 落账≥need 自愈向（多余缓冲滞 funding 户下拍 deficit 收敛归集）。
func ferryBufferAmt(ccy string) float64 {
	if cryptoNotionalCcy(ccy) {
		return 1e-8
	}
	return 0.01
}

// ferryConfirmEps 摆渡后余额确认闸容差（币种化）：USD 稳定币=0.01
// 原值（ferryAvailEps 语义不动）；crypto=1e-9——venue 8dp 精度
// （1e-8）之下只吸 float 噪声不吞真短欠（avail/sz 皆 8dp 对齐时
// 差<1e-8 即等值，差≥1e-8=venue 视粒度真短欠必须拦）。
func ferryConfirmEps(ccy string) float64 {
	if cryptoNotionalCcy(ccy) {
		return 1e-9
	}
	return 0.01
}
