package perfnav

// earnscan.go —— B2 bill 扫描证据产线（O-100003 spec§2+CTO④裁）：
// venue /asset/bills 分页直读→Earn 本金流逐流明细+集合级扫描
// 证据锚。读件注入式（AssetBillFetch——okxexec.AssetBills 由
// 调用侧适配；perfnav 保持 venue 无关纯域）。
//
// 口径钉死（spec§2+earnrecon.go 契约）：
//   - type75=Simple Earn subscription→in（funding 侧 balChg
//     应为负——earn 获本金）；type76=redemption→out；
//   - type130/131=账户划转腿**禁传** Earn 本金流（钱未进出
//     earn 产品——内部移位，计入=双计/错扣）；
//   - 流窗=(epochTS,cutoffTS] 左开右闭——窗外流不属本 epoch
//     面（resolveEarnFlows 同闸兜底，collector 先按窗过滤并
//     留机器可读证据）；
//   - 证据落点双层（CTO④）：本件产结构化证据串+明细行集，
//     ops_event 摘要行+share/forensics 明细件由调用侧落——
//     禁专表增生。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// AssetBillRow /asset/bills 归一行（venue 原值——BalChg 须保
// 十进制原串精度，float64 往返=舍入险，调用侧从 Raw 重解析
// balChg 串喂入）。
type AssetBillRow struct {
	BillID string
	Ccy    string
	TsMs   int64
	Type   string
	BalChg string
}

// AssetBillFetch 分页读件注入——afterBillID=上页最旧 billId
// 游标（""=最新首页）；返回新→旧序页（venue 序——页内 ts
// 非增，页间衔接由调用侧游标保证）。
type AssetBillFetch func(ctx context.Context, afterBillID string) ([]AssetBillRow, error)

// earnBillTypes Earn 本金流 bill type 闭集（spec§2 钉死——
// 75=in/76=out；130/131 划转显式排除计 TransferRows 证据列）。
var earnBillTypes = map[string]EarnFlowDirection{
	"75": EarnFlowIn,
	"76": EarnFlowOut,
}

// earnScanMaxPages 分页安全顶——50 页×100=5000 行；超界=扫描
// 不完备 fail-closed 显式拒（禁静默截断产零流伪证）。
const earnScanMaxPages = 50

// EarnBillScan 扫描产出——Flows=逐流明细（canonical 未排序，
// resolveEarnFlows 内排）；FlowCheck() 装 EarnFlowCheck；
// Anomalies=符号矛盾/解析败行（显式列示不静默吞）。
type EarnBillScan struct {
	Flows           []EarnPrincipalFlow
	Pages           int
	RowsScanned     int // 全部拉取行（含窗外/异型——完备性分母）
	RowsInWindow    int // 窗内 ccy 命中行（75/76+130/131+他型）
	TransferRows    int // 窗内 type130/131 划转行（显式排除计数）
	BillIDHi        string
	BillIDLo        string
	Anomalies       []string
	flowEvidenceRef string
	net             *big.Rat
}

// FlowCheck 产 EarnFlowCheck——flows 非空→逐流明细+集合证据；
// 零流→ZeroFlowVerified+同一证据锚（扫描完备性=零流核验本体，
// FIX §3.5——零流与有流同要求 FlowEvidenceRef）。
func (s *EarnBillScan) FlowCheck() EarnFlowCheck {
	ck := EarnFlowCheck{FlowEvidenceRef: s.flowEvidenceRef}
	if len(s.Flows) == 0 {
		ck.ZeroFlowVerified = true
	} else {
		ck.Flows = s.Flows
		ck.NetPrincipalFlow = s.net
	}
	return ck
}

// ScanEarnPrincipalBills /asset/bills 分页扫描→Earn 本金流。
// asset=目标币种（venue ccy 原值大小写归一）；epochTS/cutoffTS
// =本金窗 (epoch,cutoff]。读败/超页=err 上抛不假零。
func ScanEarnPrincipalBills(ctx context.Context, fetch AssetBillFetch,
	asset string, epochTS, cutoffTS time.Time) (*EarnBillScan, error) {
	if fetch == nil {
		return nil, fmt.Errorf("perfnav: earn bill 扫描读件缺席")
	}
	if epochTS.IsZero() || cutoffTS.IsZero() || !epochTS.Before(cutoffTS) {
		return nil, fmt.Errorf("perfnav: earn bill 扫描窗非法 epoch=%v cutoff=%v", epochTS, cutoffTS)
	}
	wantCcy := strings.ToUpper(strings.TrimSpace(asset))
	if wantCcy == "" {
		return nil, fmt.Errorf("perfnav: earn bill 扫描 asset 缺席")
	}
	s := &EarnBillScan{}
	var matched []string // hash 素材行（billID|type|ccy|ts|balChg）
	after := ""
	done := false
	for page := 0; page < earnScanMaxPages && !done; page++ {
		rows, err := fetch(ctx, after)
		if err != nil {
			return nil, fmt.Errorf("perfnav: earn bill 扫描第%d页读败: %w", page+1, err)
		}
		if len(rows) == 0 {
			done = true // venue 史尽
			break
		}
		s.Pages++
		pageOldestBoundary := false
		for _, r := range rows {
			s.RowsScanned++
			ts := time.UnixMilli(r.TsMs).UTC()
			ccy := strings.ToUpper(strings.TrimSpace(r.Ccy))
			typ := strings.TrimSpace(r.Type)
			// 窗内判定先行——窗外行只计 scanned 不入任何桶；
			// ts<=epochTS=越过本金窗下沿（新→旧序——本页余行
			// 与后续页全更旧，页末置边界标记页后收）。
			if !ts.After(epochTS) {
				pageOldestBoundary = true
				continue
			}
			if ts.After(cutoffTS) {
				continue // cutoff 后行——扫描面内但非本窗
			}
			if ccy != wantCcy {
				continue
			}
			s.RowsInWindow++
			if typ == "130" || typ == "131" {
				s.TransferRows++ // 划转腿显式排除——证据列示
				continue
			}
			dir, ok := earnBillTypes[typ]
			if !ok {
				continue // 其他型=非 earn 本金面（75/76 闭集外）
			}
			qty, perr := ParseRat(strings.TrimSpace(r.BalChg))
			if perr != nil || qty == nil || qty.Sign() == 0 {
				s.Anomalies = append(s.Anomalies, fmt.Sprintf(
					"bill %s type=%s ccy=%s balChg=%q 解析败/零值", r.BillID, typ, ccy, r.BalChg))
				continue
			}
			// 符号一致性闸：75 申购 funding 侧 balChg 应<0、
			// 76 赎回应>0——矛盾=venue 方言异常显式列不静默
			// 翻向（错向流入=本金面污染）。
			neg := qty.Sign() < 0
			if (typ == "75" && !neg) || (typ == "76" && neg) {
				s.Anomalies = append(s.Anomalies, fmt.Sprintf(
					"bill %s type=%s balChg=%s 符号与型别语义矛盾", r.BillID, typ, r.BalChg))
				continue
			}
			mag := new(big.Rat).Abs(qty)
			if s.BillIDHi == "" || r.BillID > s.BillIDHi {
				s.BillIDHi = r.BillID
			}
			if s.BillIDLo == "" || r.BillID < s.BillIDLo {
				s.BillIDLo = r.BillID
			}
			matched = append(matched, strings.Join([]string{
				r.BillID, typ, ccy, ts.Format("2006-01-02T15:04:05.000Z"),
				strings.TrimSpace(r.BalChg)}, "|"))
			s.Flows = append(s.Flows, EarnPrincipalFlow{
				Asset: wantCcy, TS: ts, Direction: dir, Qty: mag,
				FlowKey:     r.BillID,
				EvidenceRef: "okx_asset_bill:" + r.BillID,
			})
			if s.net == nil {
				s.net = new(big.Rat)
			}
			signed := new(big.Rat).Set(mag)
			if dir == EarnFlowOut {
				signed.Neg(signed)
			}
			s.net.Add(s.net, signed)
		}
		// 页内已触窗下沿→后续页全更旧（venue 新→旧序）——收。
		if pageOldestBoundary {
			done = true
			break
		}
		// 游标=本页最旧行 billId（rows 末行=最旧——venue 序）。
		after = rows[len(rows)-1].BillID
	}
	if !done {
		// 撞顶未见窗下沿也未史尽=史太深/游标异常——不完备显式拒。
		return nil, fmt.Errorf("perfnav: earn bill 扫描超 %d 页未达窗下沿——扫描不完备", earnScanMaxPages)
	}
	// 集合级证据 hash——matched 集 canonical（已按拉取序=新→旧，
	// 排序归一防页序漂移）sha256。
	sort.Strings(matched)
	sum := sha256.Sum256([]byte(strings.Join(matched, "\n")))
	s.flowEvidenceRef = fmt.Sprintf(
		"okx:/asset/bills ccy=%s window=(%s,%s] types=75/76_excl_130/131 pages=%d scanned=%d in_window=%d transfers=%d flows=%d anomalies=%d bills=%s..%s sha256=%s",
		wantCcy,
		epochTS.UTC().Format("2006-01-02T15:04:05Z"),
		cutoffTS.UTC().Format("2006-01-02T15:04:05Z"),
		s.Pages, s.RowsScanned, s.RowsInWindow, s.TransferRows,
		len(s.Flows), len(s.Anomalies), s.BillIDLo, s.BillIDHi,
		hex.EncodeToString(sum[:8]))
	return s, nil
}
