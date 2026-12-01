// binance_dci_epoch_test.go —— O-52774 纪元判纯函数锚（独立件——
// 旧码证红时可整件摘除不碍行为锚编译）。
package funding

import (
	"testing"
	"time"
)

// TestDCIPreEpochJudge 纪元判纯函数锚（settleDate<epoch=纪元前；
// 缺 settleDate=不判纪元前 fail-closed 落现状径）。
func TestDCIPreEpochJudge(t *testing.T) {
	ep := dciEpochT
	if !dciPreEpoch(mkDCIPos("a", "SETTLED", ep.Add(-time.Hour)), ep) {
		t.Fatal("settleDate<epoch 应判纪元前")
	}
	if dciPreEpoch(mkDCIPos("b", "SETTLED", ep), ep) {
		t.Fatal("settleDate=epoch 不判纪元前")
	}
	if dciPreEpoch(mkDCIPos("c", "SETTLED", ep.Add(time.Hour)), ep) {
		t.Fatal("settleDate>epoch 不判纪元前")
	}
	if dciPreEpoch(mkDCIPos("d", "SETTLED", time.Time{}), ep) {
		t.Fatal("settleDate 缺=不判纪元前（fail-closed 落现状径）")
	}
}
