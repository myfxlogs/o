// nervecensus_func.go —— O-69400 功能活性神经层·件③判读件（自
// nervecensus.go 拆出——check-lines 300 行棘轮；判读逻辑零改动搬迁）。
package hunger

import (
	"context"
	"encoding/json"
	"time"
)

// funcDigestStale 功能证据新鲜窗——digest 契约拍距 1h（earn 侧
// digestEvery），3h=允许连丢两拍再判功能死（重启/IO 抖动宽限）。
const funcDigestStale = 3 * time.Hour

// funcAliveVerdicts 功能活性判词集——digest verdict 机读契约
// （internal/earn/digest.go econDigest；形态一般化=任一经济器官
// 产出同构 JSON 帧即入判读，census 不 import organ 内部件）。
var funcAliveVerdicts = map[string]bool{
	"action": true, "action_fail": true, "warrant": true,
}

// funcVital 功能证据链判读（O-69400 件③——invariant 列从文本升级
// 为可求值判据：搏动在∧(行动在∨有据饥饿在)）。返死因类（"F"）
// 或空串=功能证据链不断。
// 断链三源全判 fdead：①digest 末行缺席（器官从未产出判词）②末行
// 陈旧>3h（产线断）③verdict=starved（有条件无行动=功能死）或
// note 解败（契约破=证据不可读按断链 fail-safe）。
func (s *Sensor) funcVital(ctx context.Context, ticket string, now time.Time) string {
	var ts time.Time
	var note *string
	if err := s.pool.QueryRow(ctx,
		`SELECT ts,note FROM ops_event WHERE event='量表' AND ticket=$1
		 ORDER BY id DESC LIMIT 1`, ticket).Scan(&ts, &note); err != nil {
		return "F" // 零行=功能证据链从未建立
	}
	if now.Sub(ts) > funcDigestStale {
		return "F" // digest 断供——器官判词面死
	}
	if note == nil {
		return "F"
	}
	var doc struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(*note), &doc); err != nil {
		return "F" // 契约破——证据不可读按断链
	}
	if !funcAliveVerdicts[doc.Verdict] {
		return "F" // starved=有条件无行动=功能死；未知判词同断链
	}
	return ""
}
