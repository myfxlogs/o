// mktstruct_digest.go —— O-69200 件③聚合面：非持仓面 market_structure
// 事件 digest 缓冲+类级单升冲刷（esc_scope='*' 聚合档约定）——从
// mktstruct_scan.go 棘轮拆分迁入（check-lines >300 基线）。
package mktstruct

import (
	"context"
	"fmt"
	"strings"

	"o/internal/platform/escpost"
)

// digestEntry 聚合缓冲元——fp 随行（digest note 携 member fps 串供
// 重启 DB 对账——见 fire fp 查径 esc_scope ANY(inst,'*')）。
type digestEntry struct {
	inst, kind, dir, anchor string
	sev                     int
	fp                      string
}

// flushDigest O-69200 件③冲刷——非持仓面 digest 缓冲按窗(digestWindow)
// 或上限(digestMax)合一类级升件：esc_class=market_structure、
// esc_scope='*' 聚合档（EscGate 冷却闸对 '*' 豁免、日预算仍按 class
// 计）；note=mktdigest 头+member 紧凑清单+fps 对账串。写败=缓冲清空
// 让位（同原 Insert 败语义——事件水印/fired 已走，重启 fp 对账兜底）。
func (d *Detector) flushDigest(ctx context.Context) {
	if len(d.digest) == 0 {
		return
	}
	now := d.now()
	if now.Sub(d.lastDigest) < digestWindow && len(d.digest) < digestMax {
		return
	}
	entries := d.digest
	if len(entries) > digestMax {
		entries = entries[:digestMax]
	}
	kinds := map[string]int{}
	tops := make([]string, 0, len(entries))
	fps := make([]string, 0, len(entries))
	for _, e := range entries {
		kinds[e.kind]++
		tops = append(tops, fmt.Sprintf("%s:%s:%s:s%d", e.inst, e.kind, e.dir, e.sev))
		fps = append(fps, e.fp)
	}
	var kb strings.Builder
	for k, c := range kinds {
		if kb.Len() > 0 {
			kb.WriteByte(',')
		}
		kb.WriteString(fmt.Sprintf("%s:%d", k, c))
	}
	note := fmt.Sprintf("mktsdigest win=%s n=%d kinds=%s items=%s fps=%s fp=mktdig:%s:n%d",
		digestWindow, len(entries), kb.String(),
		strings.Join(tops, ";"), strings.Join(fps, ";"),
		d.lastDigest.UTC().Format("20060102T1504"), len(entries))
	_, _ = escpost.Insert(ctx, d.pool, "market_structure", "*", note, 0)
	// 溢出段留缓冲下窗再冲（fps 未入账不丢对账——防重启重火）。
	d.digest = append([]digestEntry(nil), d.digest[len(entries):]...)
	d.lastDigest = now
}
