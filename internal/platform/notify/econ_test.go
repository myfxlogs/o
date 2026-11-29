// econ_test.go —— O-47634 播报签+龄闸锚测：pending 全龄内→Scan 零推；
// 含>48h 老行→推【播报】签+最老龄+待办语义零混；关态零推维持；
// 零 pending 零推。fin_econ_lesson 真实迁移面+显式 ts fixture。
package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestEconDigestAgeGate(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM fin_econ_lesson`); err != nil {
		t.Fatal(err)
	}
	fs := &fakeSender{}
	ec := NewEcon(pool, fs, func() string { return "c1" }, func() bool { return true })

	// ① 龄内 pending（新 ts 行）→ 零推（龄闸——pending>0 不再即推）
	if _, err := pool.Exec(ctx, `INSERT INTO fin_econ_lesson(kind,entity_ref,numbers,ts)
		VALUES('settled_loss','econ-agegate-fresh','{}',now())`); err != nil {
		t.Fatal(err)
	}
	if err := ec.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fs.sent) != 0 {
		t.Fatalf("龄内 pending 应零推（龄闸）: %v", fs.sent)
	}

	// ② 掺入 >48h 老行 → 推【播报】签+最老龄（全队列深度可见）
	old := time.Now().Add(-49 * time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_econ_lesson(kind,entity_ref,numbers,ts)
		VALUES('semantic_caliber','econ-agegate-old','{}',$1)`, old); err != nil {
		t.Fatal(err)
	}
	if err := ec.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fs.sent) != 1 {
		t.Fatalf("超龄 pending 应推一条: %d", len(fs.sent))
	}
	msg := fs.sent[0]
	for _, want := range []string{
		"【播报】", "经济案队列 2 件", "最老 49.",
		"机器自裁队列非待办", "决策席掉队",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("播报文案缺件 %q: %q", want, msg)
		}
	}
	if strings.Contains(msg, "【经济案】") || strings.Contains(msg, "待裁") {
		t.Fatalf("播报签不得混待办语义: %q", msg)
	}

	// ③ 关态零推维持（on=false——超龄行在册仍不发）
	ecOff := NewEcon(pool, fs, func() string { return "c1" }, func() bool { return false })
	if err := ecOff.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fs.sent) != 1 {
		t.Fatalf("关态应零推: %d", len(fs.sent))
	}

	// ④ 零 pending 零推（清场后复扫）
	if _, err := pool.Exec(ctx, `DELETE FROM fin_econ_lesson`); err != nil {
		t.Fatal(err)
	}
	if err := ec.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fs.sent) != 1 {
		t.Fatalf("零 pending 应零推: %d", len(fs.sent))
	}
}
