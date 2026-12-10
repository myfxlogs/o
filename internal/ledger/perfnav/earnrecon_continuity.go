package perfnav

import (
	"fmt"
	"time"
)

// earnrecon_continuity.go —— Earn epoch 重建覆盖窗连续性判据
// （earnrecon.go 拆出过行闸棘轮）。

// continuityMaxGap 连续性阈值硬上限=90min——CTO 二轮补强②钉死：
// 阈值独立于嫌疑窗口（禁同窗口 median 自适应——系统性隔行缺失
// 会把间隔中位数推至 ~120min 使 1.5×median 自我放宽漏检）；90min
// 为当前实证 cadence 硬界（真行间隔 54.4–66.6min，>90min 缺段=0，
// 余量 ~35%）。未来 cadence 证据不同须用独立 venue/cadence 证据
// 或已证完整参考窗，不得用待证窗口自证。
const continuityMaxGap = 90 * time.Minute

// setPreAnchor 落 pre-epoch 锚点证据面（ts≤epoch 末行）。
func setPreAnchor(recon *EarnEpochRecon, pre []LendingHistoryRow) {
	if len(pre) > 0 {
		recon.LastPreEpochAnchorTS = pre[len(pre)-1].TS.UTC() // FIX §6 canonical
	}
}

// continuityGapReason 覆盖窗连续性判据——返回 ""=已证完整，
// 非空=unproven 原因。覆盖窗=pre-epoch 锚点→post rows→
// inventory cutoff 全链（CTO 二轮补强③）：
//   - 无 post-epoch 行=no_post_epoch_settlement_rows；
//   - 无 pre-epoch 锚点=no_pre_epoch_anchor（epoch 边界无证——
//     首个 post 行可能是迟到行被误当 epoch 应计且漏扣前序
//     滚入；spec 明示不得用 first_post−epoch 间隔替代锚点）；
//   - head_gap=first_post−last_pre 超阈（epoch 后前几行缺失）；
//   - mid_gap=相邻 post 间隔超阈；tail_gap=cutoff−末行超阈。
//
// 任一段缺证=fail-closed unproven。
func continuityGapReason(pre, post []LendingHistoryRow, cutoff time.Time) string {
	if len(post) == 0 {
		return "no_post_epoch_settlement_rows"
	}
	if len(pre) == 0 {
		return "no_pre_epoch_anchor"
	}
	if head := post[0].TS.Sub(pre[len(pre)-1].TS); head > continuityMaxGap {
		return fmt.Sprintf("head_gap_%s>threshold_%s",
			head, continuityMaxGap)
	}
	for i := 1; i < len(post); i++ {
		if d := post[i].TS.Sub(post[i-1].TS); d > continuityMaxGap {
			return fmt.Sprintf("mid_gap_%s@%s>threshold_%s",
				d, post[i].TS.UTC().Format(time.RFC3339), continuityMaxGap)
		}
	}
	if tail := cutoff.Sub(post[len(post)-1].TS); tail > continuityMaxGap {
		return fmt.Sprintf("tail_gap_%s>threshold_%s",
			tail, continuityMaxGap)
	}
	return ""
}
