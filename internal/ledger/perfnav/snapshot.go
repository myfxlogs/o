package perfnav

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// snapshot.go —— 输入快照哈希规范序列化（O-99995 CTO 裁定③——
// snapshot_hash 全覆盖：腿级 23 字段+missing 读败声明+phantom
// 核销+应计未决+baseline+枚举基/intraday+strike 级声明+units；
// 任一字段变更=输入快照变更=hash 必变，单字段敏感性+重放稳定
// 由 strike_test 锚钉死）。从 strike.go 拆出过行闸棘轮。

// triStr 三态 bool 规范序列化——nil=未声明/unknown。
func triStr(b *bool) string {
	if b == nil {
		return "u"
	}
	if *b {
		return "t"
	}
	return "f"
}

// phantomKey PhantomWriteoff canonical 排序键——与 PHANTOM
// 序列化行同字段序（语义无序集合的确定性次序）。
func phantomKey(p PhantomWriteoff) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s",
		p.Venue, p.AccountID, p.Asset,
		RatOrNil(p.LedgerClaim).RatString(), RatOrNil(p.FeeQty).RatString(),
		p.FeeBillRef, p.Reason, p.EvidenceRef)
}

// snapshotHash 输入快照哈希——规范序列化腿全集+幻影核销+应计未决
// +baseline+枚举基/intraday+strike 级声明 sha256（重放/审计锚：
// 同输入集合同 hash；含非计费腿与声明面——快照=事实面非计费面）。
// CTO 裁定③全覆盖：valuation_model/confidence/price_source/
// post_epoch_flow/recon_note/shadow_base_proven/earn_recon/
// evidence_ref 等腿级字段全入 hash——任一字段变更=输入快照
// 变更（单字段敏感性由 strike_test 锚钉死）。
func snapshotHash(legs []InputLeg, missing []MissingLeg,
	phantoms []PhantomWriteoff,
	accruedUSD *big.Rat, accruedItems []string,
	baselineID string, baselineStatus BaselineStatus,
	enumBasis EnumerationBasis, intraday bool,
	scopeVersion, valuationConf string,
	riskAdj, deployed, unitsOutstanding *big.Rat) string {
	sorted := make([]InputLeg, len(legs))
	copy(sorted, legs)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := legKey(sorted[i]), legKey(sorted[j])
		if a != b {
			return a < b
		}
		return RatDecimal(sorted[i].AssetQty, 8) < RatDecimal(sorted[j].AssetQty, 8)
	})
	var sb strings.Builder
	for _, l := range sorted {
		// earn_recon 规范序列化——jsonb 落账同形（encoding/json 对
		// *big.Rat 走 MarshalText 分数形、time.Time RFC3339——同
		// 输入同字节=重放稳定）。
		reconJSON := ""
		if l.EarnRecon != nil {
			if b, err := json.Marshal(l.EarnRecon); err == nil {
				reconJSON = string(b)
			} else {
				reconJSON = "<marshal_err>"
			}
		}
		fmt.Fprintf(&sb,
			"%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s\n",
			l.Venue, l.AccountID, l.Asset,
			RatDecimal(l.AssetQty, 18), RatDecimal(l.LiabilityQty, 18),
			RatOrNil(l.PriceUSD).RatString(),
			l.SourceType, l.ScopeState, l.NetGroup, l.NetRole, l.LegKey,
			l.CapitalClass, scopeDeployableStr(l.ScopeDeployable),
			l.ValuationModel, l.Confidence, l.PriceSource,
			triStr(l.PostEpochFlow), l.ReconNote, triStr(l.ShadowBaseProven),
			l.EvidenceRef, reconJSON,
			l.SourceTS.UTC().Format(time.RFC3339Nano), triStr(l.PreEpochExists))
	}
	// collector 读败声明面入 hash——missing 变化=输入快照变化
	// （official→rejected 覆写判定依赖：同腿集不同 missing
	// 必须异 hash 才能触发态机闸，CTO 裁定② fail-closed）。
	missSorted := make([]MissingLeg, len(missing))
	copy(missSorted, missing)
	sort.Slice(missSorted, func(i, j int) bool {
		return fmt.Sprintf("%s|%s|%s|%s|%s", missSorted[i].Venue,
			missSorted[i].AccountID, missSorted[i].Asset,
			missSorted[i].ScopeState, missSorted[i].Reason) <
			fmt.Sprintf("%s|%s|%s|%s|%s", missSorted[j].Venue,
				missSorted[j].AccountID, missSorted[j].Asset,
				missSorted[j].ScopeState, missSorted[j].Reason)
	})
	for _, m := range missSorted {
		fmt.Fprintf(&sb, "MISS|%s|%s|%s|%s|%s\n",
			m.Venue, m.AccountID, m.Asset, m.ScopeState, m.Reason)
	}
	// 幻影核销+应计未决声明面入 hash——声明变更=输入快照变更；
	// 两集合语义无序→canonical sort 后序列化（CTO 四轮补②——
	// 同集换序必同 hash，否则重放/态机判据被序噪声污染）。
	phSorted := make([]PhantomWriteoff, len(phantoms))
	copy(phSorted, phantoms)
	sort.Slice(phSorted, func(i, j int) bool {
		return phantomKey(phSorted[i]) < phantomKey(phSorted[j])
	})
	for _, p := range phSorted {
		fmt.Fprintf(&sb, "PHANTOM|%s|%s|%s|%s|%s|%s|%s|%s\n",
			p.Venue, p.AccountID, p.Asset,
			RatOrNil(p.LedgerClaim).RatString(), RatOrNil(p.FeeQty).RatString(),
			p.FeeBillRef, p.Reason, p.EvidenceRef)
	}
	accruedSorted := make([]string, len(accruedItems))
	copy(accruedSorted, accruedItems)
	sort.Strings(accruedSorted)
	fmt.Fprintf(&sb, "ACCRUED|%s|%s\n",
		RatOrNil(accruedUSD).RatString(), strings.Join(accruedSorted, ","))
	fmt.Fprintf(&sb, "BASELINE|%s|%s\n", baselineID, baselineStatus)
	fmt.Fprintf(&sb, "STRIKE|%s|%t|%s|%s|%s|%s|%s\n",
		scopeVersion, intraday, enumBasis, valuationConf,
		RatOrNil(riskAdj).RatString(), RatOrNil(deployed).RatString(),
		RatOrNil(unitsOutstanding).RatString())
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}
