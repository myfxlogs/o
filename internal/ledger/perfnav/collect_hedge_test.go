package perfnav

// collect_hedge_test.go —— net_group 对冲配对标记验收（O-100003
// spec⑤ SATS hedge 聚合——现货+空头 SWAP 同组、裸仓/多头/无现货
// 侧不标、幂等）。

import (
	"math/big"
	"testing"
)

func hedgeLeg(asset string, qty string, priceSrc string) InputLeg {
	q, _ := new(big.Rat).SetString(qty)
	return InputLeg{
		Venue: "okx", AccountID: "okx:trading", Asset: asset,
		AssetQty: q, LegKey: "k:" + asset, NetRole: NetStandalone,
		PriceSource: priceSrc,
	}
}

func TestTagHedgeNetGroupsPairsSpotAndShortSwap(t *testing.T) {
	legs := []InputLeg{
		hedgeLeg("SATS", "100", "usd_par"),
		hedgeLeg("SATS-USDT-SWAP", "-50", "venue_upl_mtm:SATS-USDT-SWAP@t"),
		hedgeLeg("BTC-USDT-SWAP", "-1", "venue_upl_mtm:BTC-USDT-SWAP@t"), // 无 BTC 现货侧→不标
	}
	TagHedgeNetGroups(legs)
	if legs[0].NetGroup != "hedge:SATS" || legs[0].NetRole != NetComponent {
		t.Fatalf("spot leg 未入组: %+v", legs[0])
	}
	if legs[1].NetGroup != "hedge:SATS" || legs[1].NetRole != NetComponent {
		t.Fatalf("swap leg 未入组: %+v", legs[1])
	}
	if legs[2].NetGroup != "" {
		t.Fatalf("无现货侧 BTC 腿被误标组: %+v", legs[2])
	}
	// 幂等——重标不动。
	TagHedgeNetGroups(legs)
	if legs[0].NetGroup != "hedge:SATS" || legs[1].NetGroup != "hedge:SATS" {
		t.Fatal("二次标记破坏组")
	}
}

func TestTagHedgeNetGroupsSkipsLongAndNegativeSpot(t *testing.T) {
	legs := []InputLeg{
		hedgeLeg("DOGE", "-5", "usd_par"), // 负残 artifact 不作对冲锚
		hedgeLeg("DOGE-USDT-SWAP", "-10", "venue_upl_mtm:DOGE-USDT-SWAP@t"),
		hedgeLeg("ETH", "3", "usd_par"),
		hedgeLeg("ETH-USDT-SWAP", "7", "venue_upl_mtm:ETH-USDT-SWAP@t"), // 多头=叠加非对冲
	}
	TagHedgeNetGroups(legs)
	for i, l := range legs {
		if l.NetGroup != "" {
			t.Fatalf("腿%d 误标组 %+v", i, l)
		}
	}
}
