package hunger

// audit_1209_depreaders_test.go —— 审计RED①（2026-12-09 饥饿感知域）：
// depConfigReaders 读面册漏登复发（KB 判例 depenum-config-reader-register-or-orphan
// 同坑第二发）——evidence 域 evidence.ladder.* 键在册+evladder_beat 实读,
// 册零登记→depblind 报假孤儿对升件#81269(config:evidence→∅ 2026-12-08 未决 v55)。
// 判例钦定「新键接入清单必含读面册登记」无闸拦=静默漏报路径再实证。
//
// 正确语义：码内 cfg.Get* 字面量实读的键域必须全量在 depConfigReaders 册
// （域无键时登记无害,有键有读者而册缺席=探针结构性假阳）。本锚扫仓对拍,
// 修复=补册登记,本测试自然 GREEN。

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func auditRedGate1209depreaders(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

var auditGetDomRe = regexp.MustCompile(`\.Get(?:Int|Float|Bool|String)?\("([a-z0-9_]+)\.`)

func TestAuditDepConfigReadersCoverage(t *testing.T) {
	auditRedGate1209depreaders(t)
	// 仓根=包目录上三级（internal/portfolio/hunger→root）。
	root := filepath.Join("..", "..", "..")
	used := map[string]string{} // 域→首个读点文件
	for _, sub := range []string{"internal", "cmd"} {
		err := filepath.Walk(filepath.Join(root, sub), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || filepath.Ext(p) != ".go" {
				return err
			}
			base := filepath.Base(p)
			if len(base) > 8 && base[len(base)-8:] == "_test.go" {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			for _, m := range auditGetDomRe.FindAllSubmatch(b, -1) {
				dom := string(m[1])
				if _, ok := used[dom]; !ok {
					used[dom] = p
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫仓败: %v", err)
		}
	}
	var orphans []string
	for dom, f := range used {
		if _, ok := depConfigReaders[dom]; !ok {
			orphans = append(orphans, dom+"←"+f)
		}
	}
	if len(orphans) > 0 {
		t.Fatalf("depConfigReaders 册漏登读域 %d 个（KB depenum-config-reader-register-or-orphan 同坑——有键即产 depblind 假孤儿对升件,#81269 evidence 在案）: %v", len(orphans), orphans)
	}
}
