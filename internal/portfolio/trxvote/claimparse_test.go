package trxvote

import (
	"errors"
	"testing"
)

// 链24h规拒识别——病案2026-12-08(重启撞链规critical假警轰炸)
func TestParseLastWithdrawMs(t *testing.T) {
	hit := errors.New("build withdraw tx: Contract validate error : The last withdraw time is 1796630916000, less than 24 hours")
	ms, ok := parseLastWithdrawMs(hit)
	if !ok || ms != 1796630916000 {
		t.Fatalf("命中解析败: ms=%d ok=%v", ms, ok)
	}
	if _, ok := parseLastWithdrawMs(errors.New("build withdraw tx: sig error")); ok {
		t.Fatal("非链规错误误判中")
	}
	if _, ok := parseLastWithdrawMs(errors.New("last withdraw time is abc")); ok {
		t.Fatal("非数字误判中")
	}
}
