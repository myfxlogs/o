// posattr.go —— O-70600 订单归因写径守望（验收机械化——「落地≠生效」
// 病灶实证：O-70530 fin_position 归因双轴落地后「当前3开仓 reason
// 全空」靠人工审计才发现；时序取证=开仓 2026-12-07T16:07Z 早于首
// 含码部署 ~00:43Z 8.5h 属合法前史非断径，但「新开仓无归因」此后
// 再发须机械哨戒不再靠人查——同 O-70580 派发超龄守望先例）：
//
//	判据面：fin_position 双侧归因存在性（cutoff=posAttrCutoff
//	  O-70530 首含码部署水位 2026-12-08T01:00Z——fin_0358 迁移
//	  与首部署 e41c9388@00:43Z 后留缓冲；cutoff 前开仓的 open 侧
//	  NULL=合法前史 spec 钦定不追溯，cutoff 后任何缺席=新病灶）：
//	  ①开侧：opened_at>cutoff ∧ reason_kv->'open' IS NULL——
//	    开仓归因缺席（reason_kv.open 恒在=OpenAttribution 装配
//	    产物，unattributed 兜底码亦非空——NULL=写径断实证）；
//	  ②平侧：closed_at>cutoff ∧ reason_kv->'close' IS NULL——
//	    平仓归因缺席（guard markClosed/margin_close/dcdrecon
//	    三径 COALESCE 合并同律——前史仓平仓侧照常落码，open 侧
//	    NULL 前史豁免不误报）。
//	任一面违例→escpost.Insert 升件 esc_scope=reason_missing
//	（薄壳只述事实：position id+inst+缺席侧载 note）——归唤知
//	处置（查写径断点/补账/判废）；24h 窗去重 droughtDedupHours
//	同例，持续违例每日重鸣不静默。
//
// 边界钉死：只报 cutoff 后缺席——cutoff 前双侧 NULL 全豁免
// （前史不追溯钦定）；reason_kv->'open'/'close' 顶层键判在不在
// 不判内容好坏（内容语义归消费面复盘环非本哨域）；fin_position
// 读面=矿工 minerAttrScan 同径先例。
package hunger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

const (
	posAttrEscClass = "订单归因"
	posAttrScope    = "reason_missing"
)

// posAttrCutoff O-70530 首含码部署水位（fin_0358 迁移+首部署
// e41c93882de7@2026-12-08T00:43Z 后留 ~17min 缓冲——其间开仓
// 理论可有可无，取整点后为界前史全豁免）。
var posAttrCutoff = time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)

// ProbePositionAttr 订单归因守望一拍：cutoff 后开/平侧归因
// 缺席集→聚合升件（缺席侧分列载 note——开侧断=写径未装/读败，
// 平侧断=markClosed 合并径断，两病灶处置径不同如实分列）。
func (s *Sensor) ProbePositionAttr(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT id, inst_id, state,
		opened_at > $1 AND (reason_kv->'open') IS NULL AS open_missing,
		closed_at IS NOT NULL AND closed_at > $1 AND (reason_kv->'close') IS NULL AS close_missing
		FROM fin_position
		WHERE (opened_at > $1 AND (reason_kv->'open') IS NULL)
		   OR (closed_at > $1 AND (reason_kv->'close') IS NULL)
		ORDER BY id`, posAttrCutoff)
	if err != nil {
		return fmt.Errorf("归因守望面读败: %w", err)
	}
	type miss struct {
		id    int64
		inst  string
		state string
		open  bool
		close bool
	}
	var hits []miss
	for rows.Next() {
		var m miss
		if err := rows.Scan(&m.id, &m.inst, &m.state, &m.open, &m.close); err != nil {
			rows.Close()
			return fmt.Errorf("归因守望扫败: %w", err)
		}
		hits = append(hits, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("归因守望迭代败: %w", err)
	}
	if len(hits) == 0 {
		return nil
	}
	var b strings.Builder
	for i, h := range hits {
		if i > 0 {
			b.WriteString("；")
		}
		var sides []string
		if h.open {
			sides = append(sides, "开侧")
		}
		if h.close {
			sides = append(sides, "平侧")
		}
		fmt.Fprintf(&b, "#%d(%s,%s缺席)", h.id, h.inst, strings.Join(sides, "+"))
	}
	_, err = escpost.Insert(ctx, s.pool, posAttrEscClass, posAttrScope,
		fmt.Sprintf("订单归因/reason_missing: fin_position 归因缺席 %d 仓（cutoff=%s 后新病灶——前史豁免）——%s——归唤知处置（查写径断点/补账/判废；验收机械化 O-70600）",
			len(hits), posAttrCutoff.Format("01-02 15:04"), b.String()),
		droughtDedupHours*time.Hour)
	return err
}
