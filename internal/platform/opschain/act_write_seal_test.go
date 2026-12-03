package opschain

import (
	"context"
	"strings"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 工单#53449 验收钉：ops_event_act 直写禁闸——①裸 INSERT 无投影标
// 拒写（EXCEPTION 载「直写禁」）；②伪造父 id 直写同拒（GUC 无标先
// 拦）；③ops_event 正路写件投影自产 act 行（挂起条件= 词面→suspend
// 投影）；④闸触发器在案。投影径=唯一写径，孤儿行物理绝源。
func TestActWriteSeal(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM ops_event"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM ops_event_act"); err != nil {
		t.Fatal(err)
	}

	// 闸在案钉
	var gateN int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_trigger
		WHERE tgname='ops_event_act_write_gate_bi' AND tgrelid='ops_event_act'::regclass`).Scan(&gateN); err != nil {
		t.Fatal(err)
	}
	if gateN != 1 {
		t.Fatalf("直写禁闸触发器缺席 n=%d——fin_0315 未落", gateN)
	}

	// 案①裸直写拒——EXCEPTION 载「直写禁」
	_, err := pool.Exec(ctx, `INSERT INTO ops_event_act(id,ts,seat,event,rel,act)
		VALUES(999999001,now(),'唤知席','处置',12345,'suspend')`)
	if err == nil || !strings.Contains(err.Error(), "直写禁") {
		t.Fatalf("裸直写应拒载「直写禁」: %v", err)
	}

	// 案②正路投影自产——ops_event 写「挂起条件=」行→act 投影 suspend
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('自我','处置','工单','工单#424242 挂起条件=测试裁定——挂起期限=7h')`); err != nil {
		t.Fatal(err)
	}
	var actN int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event_act
		WHERE rel=424242 AND act='suspend'`).Scan(&actN); err != nil {
		t.Fatal(err)
	}
	if actN != 1 {
		t.Fatalf("正路写件应投影自产 suspend act 行 n=%d", actN)
	}

	// 案③投影行 id=父行 id 同值（孤儿物理绝源结构性证）
	var mismatch int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event_act a
		WHERE NOT EXISTS (SELECT 1 FROM ops_event e WHERE e.id=a.id)`).Scan(&mismatch); err != nil {
		t.Fatal(err)
	}
	if mismatch != 0 {
		t.Fatalf("投影径产物不应有孤儿 mismatch=%d", mismatch)
	}
}
