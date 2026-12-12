package funding

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// fakeAssetSrc 可编程 funding 户账单源（pages 逐页弹夹——after 游标推进）。
type fakeAssetSrc struct{ pages map[string][]AssetBill }

func (f fakeAssetSrc) AssetBills(ctx context.Context, after string) ([]AssetBill, error) {
	return f.pages[after], nil
}

// O-46391 锚：type→kind 映射全谱——内部划转腿→acct_transfer@okx:funding、
// deposit/withdraw 显式排除、DCD type160-163 源行留档零现金行（工单#68901
// 双计防闸）、未识别→unmapped_bill、bill_id=ab- 前缀、幂等。
func TestAssetBillsTypeMapping(t *testing.T) {
	ctx, pool := setup(t)
	seedBaseline(t, ctx, pool)
	nowMs := time.Now().Add(-time.Minute).UnixMilli()
	bills := []AssetBill{
		{BillID: "a75", Ccy: "USDT", TsMs: nowMs, BalChg: -100, Type: "75", Raw: []byte(`{"type":75}`)},
		{BillID: "a76", Ccy: "USDT", TsMs: nowMs + 1, BalChg: 452.25, Type: "76", Raw: []byte(`{}`)},
		{BillID: "a130", Ccy: "USDT", TsMs: nowMs + 2, BalChg: 50, Type: "130", Raw: []byte(`{}`)},
		{BillID: "a131", Ccy: "USDT", TsMs: nowMs + 3, BalChg: -50, Type: "131", Raw: []byte(`{}`)},
		{BillID: "a160", Ccy: "BTC", TsMs: nowMs + 4, BalChg: -0.02, Type: "160", Raw: []byte(`{}`)},
		{BillID: "a1", Ccy: "USDT", TsMs: nowMs + 5, BalChg: 500, Type: "1", Raw: []byte(`{}`)},   // Deposit——专属径排除
		{BillID: "a2", Ccy: "USDT", TsMs: nowMs + 6, BalChg: -30, Type: "2", Raw: []byte(`{}`)},   // Withdrawal——专属径排除
		{BillID: "a999", Ccy: "USDT", TsMs: nowMs + 7, BalChg: 7, Type: "999", Raw: []byte(`{}`)}, // 未识别→unmapped_bill
		{BillID: "a0", Ccy: "USDT", TsMs: nowMs + 8, BalChg: 0, Type: "76", Raw: []byte(`{}`)},    // 零变动不产现金行
	}
	ing := NewAssetBillIngester(pool, fakeAssetSrc{pages: map[string][]AssetBill{"": bills}})
	n, err := ing.Ingest(ctx)
	if err != nil {
		t.Fatalf("Ingest 败: %v", err)
	}
	// cashflow 行=75/76/130/131 四票双腿 acct_transfer(8) + 999 一笔
	// unmapped=9（O-70690 对家腿同簿）
	if n != 9 {
		t.Fatalf("首拉应记 9 现金行 got=%d", n)
	}
	// 幂等重放零新记
	n, err = ing.Ingest(ctx)
	if err != nil || n != 0 {
		t.Fatalf("重放应 0 新记 got=%d err=%v", n, err)
	}
	// 断言：acct_transfer funding 户腿四行+对家户腿四行（O-70690 双边同簿）
	var cnt int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_ref=b.id
		WHERE c.kind='acct_transfer' AND c.account_id='okx:funding'
		  AND c.class='transfer' AND b.bill_id LIKE 'ab-%'`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 4 {
		t.Fatalf("acct_transfer@okx:funding 应 4 行 got=%d", cnt)
	}
	// 对家腿：75/76→okx:earn（-bal_chg 反向）、130/131→okx:trading
	for acct, want := range map[string]int{"okx:earn": 2, "okx:trading": 2} {
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
			JOIN fin_venue_bill b ON c.source_ref=b.id
			WHERE c.kind='acct_transfer' AND c.account_id=$1 AND b.bill_id LIKE 'ab-%'`,
			acct).Scan(&cnt); err != nil {
			t.Fatal(err)
		}
		if cnt != want {
			t.Fatalf("acct_transfer@%s 应 %d 行 got=%d", acct, want, cnt)
		}
	}
	// 双腿镜像守恒：每票 funding+对家 Σ=0 且同 source_ref 配对
	// （O-100025 验收锚收紧——「分毫不差」=精确零非容差：numeric
	// 精确互反和恒=0，容差>0 会放跑末位舍入不对称病灶）
	var bad int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM (
		SELECT c.source_ref FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_ref=b.id
		WHERE c.kind='acct_transfer' AND b.bill_id LIKE 'ab-%'
		GROUP BY c.source_ref HAVING sum(c.amount)<>0) t`).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	if bad != 0 {
		t.Fatalf("划转双腿应镜像守恒（Σ=0 精确）违例票=%d", bad)
	}
	// 排除面：type1/2 零现金行（bill 源行在）
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_ref=b.id
		WHERE b.bill_id IN ('ab-a1','ab-a2')`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 0 {
		t.Fatalf("type1/2 不应产现金行 got=%d", cnt)
	}
	var bills1 int
	pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_bill WHERE bill_id IN ('ab-a1','ab-a2')`).Scan(&bills1)
	if bills1 != 2 {
		t.Fatalf("type1/2 bill 源行应留档 got=%d", bills1)
	}
	// DCD type160：bill 源行留档但零现金行（现金腿归 dcdrecon 订单凭据径）。
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_ref=b.id WHERE b.bill_id='ab-a160'`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 0 {
		t.Fatalf("DCD type160 不应产现金行 got=%d", cnt)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_bill WHERE bill_id='ab-a160'`).Scan(&cnt); err != nil || cnt != 1 {
		t.Fatalf("DCD type160 bill 源行应留档 got=%d err=%v", cnt, err)
	}
	// unmapped_bill 归户=触发器 okx:legacy
	var acct string
	if err := pool.QueryRow(ctx, `SELECT account_id FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_ref=b.id
		WHERE c.kind='unmapped_bill' AND b.bill_id='ab-a999'`).Scan(&acct); err != nil {
		t.Fatal(err)
	}
	if acct != "okx:legacy" {
		t.Fatalf("unmapped_bill 归户应 okx:legacy got=%s", acct)
	}
}

// O-46391 锚：账基线前史跳过（deposit.go T-0149 范式镜像）。
func TestAssetBillsPreBaselineSkip(t *testing.T) {
	ctx, pool := setup(t)
	// 账基线=一行远古 cashflow（min(occurred_at) 锚）
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('deposit','okx','USDT',1000,1,'test',now()-interval '30 days')`); err != nil {
		t.Fatal(err)
	}
	oldMs := time.Now().Add(-40 * 24 * time.Hour).UnixMilli() // 基线前
	newMs := time.Now().Add(-time.Hour).UnixMilli()           // 基线后
	ing := NewAssetBillIngester(pool, fakeAssetSrc{pages: map[string][]AssetBill{"": {
		{BillID: "old1", Ccy: "USDT", TsMs: oldMs, BalChg: 50, Type: "131", Raw: []byte(`{}`)},
		{BillID: "new1", Ccy: "USDT", TsMs: newMs, BalChg: -50, Type: "131", Raw: []byte(`{}`)},
	}}})
	n, err := ing.Ingest(ctx)
	if err != nil || n != 2 {
		t.Fatalf("基线前应跳过仅新行入账（双腿）got=%d err=%v", n, err)
	}
	var cnt int
	pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_bill WHERE bill_id='ab-old1'`).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("基线前行不应留 bill 源行 got=%d", cnt)
	}
}

// O-47224 锚：rebase_owner_decree 锚行时点抬基线——重锚后旧账时代腿
// 回补跳过（occurred<锚=已被 recon_adjust 吸收的双计域），锚后新腿照簿。
func TestAssetBillsRebaseAnchorSkip(t *testing.T) {
	ctx, pool := setup(t)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('deposit','okx','USDT',1000,1,'test',now()-interval '30 days')`); err != nil {
		t.Fatal(err)
	}
	// 重锚簿记锚=1h 前（occurred_at=锚时点）
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
		VALUES('recon_adjust','okx','USDT',-1511.17,47221,'rebase_owner_decree',now()-interval '1 hour','okx:funding')`); err != nil {
		t.Fatal(err)
	}
	preMs := time.Now().Add(-2 * time.Hour).UnixMilli()     // >min基线但<rebase锚——双计域
	postMs := time.Now().Add(-30 * time.Minute).UnixMilli() // >rebase锚——新账时代
	ing := NewAssetBillIngester(pool, fakeAssetSrc{pages: map[string][]AssetBill{"": {
		{BillID: "rb-pre", Ccy: "USDT", TsMs: preMs, BalChg: 50, Type: "131", Raw: []byte(`{}`)},
		{BillID: "rb-post", Ccy: "USDT", TsMs: postMs, BalChg: -50, Type: "131", Raw: []byte(`{}`)},
	}}})
	n, err := ing.Ingest(ctx)
	if err != nil || n != 2 {
		t.Fatalf("rebase锚前应跳过仅锚后行入账（双腿）got=%d err=%v", n, err)
	}
	var cnt int
	pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_bill WHERE bill_id='ab-rb-pre'`).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("rebase锚前行不应留 bill 源行 got=%d", cnt)
	}
}

// O-46391 锚：分页游标——首页满页（100 行）→after=末行 billId 拉次页。
func TestAssetBillsPagination(t *testing.T) {
	ctx, pool := setup(t)
	seedBaseline(t, ctx, pool)
	nowMs := time.Now().Add(-time.Minute).UnixMilli()
	page1 := make([]AssetBill, 100)
	for i := range page1 {
		page1[i] = AssetBill{BillID: fmt.Sprintf("p1-%03d", i),
			Ccy: "USDT", TsMs: nowMs + int64(i), BalChg: -1, Type: "131", Raw: []byte(`{}`)}
	}
	// 末行 billId 作 after 游标——页2 单行尾页
	last := page1[99].BillID
	ing := NewAssetBillIngester(pool, fakeAssetSrc{pages: map[string][]AssetBill{
		"":   page1,
		last: {{BillID: "p2x", Ccy: "USDT", TsMs: nowMs + 200, BalChg: 9, Type: "130", Raw: []byte(`{}`)}},
	}})
	n, err := ing.Ingest(ctx)
	if err != nil {
		t.Fatalf("分页 Ingest 败: %v", err)
	}
	if n != 202 {
		t.Fatalf("两页应记 202 现金行（101 票×双腿）got=%d", n)
	}
}
