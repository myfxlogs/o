package main

import (
	"os"
	"path/filepath"
	"testing"
)

// ingest 核心测试随 shared 包迁 internal/platform/credput/credput_test.go
// （O-60950——secput CLI 与前端 /cred/ingest 同库逻辑单源，测试随核走）。
// 本文件只留 CLI 独有面：shredFile 源文件销毁。

func TestShredFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "drop.txt")
	if err := os.WriteFile(p, []byte("plaintext-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := shredFile(p); err != nil {
		t.Fatalf("shred: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("源文件应已删, stat err=%v", err)
	}
	if err := shredFile(p); err == nil {
		t.Fatal("二次 shred 应败（文件已无）")
	}
}
