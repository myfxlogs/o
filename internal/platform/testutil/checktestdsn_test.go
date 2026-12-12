package testutil

// checktestdsn_test.go —— O-100014② 测试PG目标硬隔离桩测（纯函数零 DB）。

import "testing"

func TestCheckTestDSN(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
		want bool // true=放行 false=拒
	}{
		{"租约标准形", "postgres://o:o@localhost:5434/o_test?sslmode=disable", true},
		{"分库尾段", "postgres://o:o@localhost:5438/o_test_s3?sslmode=disable", true},
		{"维护库postgres", "postgres://o:o@localhost:5434/postgres?sslmode=disable", true},
		{"prod库名o", "postgres://o:o@localhost:15433/o?sslmode=disable", false}, // 隧道端口+生产库双拒
		{"prod端口假o_test名", "postgres://o:o@127.0.0.1:15433/o_test?sslmode=disable", false},
		{"越界端口", "postgres://o:o@localhost:5432/o_test?sslmode=disable", false},
		{"测试端口假库名", "postgres://o:o@localhost:5434/o?sslmode=disable", false}, // 库名闸独立生效
		{"空库名", "postgres://o:o@localhost:5434/?sslmode=disable", false},
		{"畸形dsn", "not-a-dsn", false},
	}
	for _, c := range cases {
		err := checkTestDSN(c.dsn)
		if c.want && err != nil {
			t.Errorf("%s: 应放行却拒: %v", c.name, err)
		}
		if !c.want && err == nil {
			t.Errorf("%s: 应拒却放行", c.name)
		}
	}
}
