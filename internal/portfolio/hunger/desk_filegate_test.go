package hunger

// desk_filegate_test.go —— O-70480/fin_0361 立案即验闸锚：
// 前瞻 desk 派发票（event∈工单/立案 ∧ tkind派生='工单' ∧ tier='desk'）
// INSERT 当场校验派发双闸——证=锚(fin_0212)∧机制三件(fin_0349)，
// malformed RAISE EXCEPTION 拒收载缺件清单；合形票入列且
// ops_ticket_desk.dispatchable 可派（投影端双闸同构保留——闸前
// 存量行/promote 升格径语义不动）。非派发类形豁免：O号票(tkind
// NULL)/方向止血(裁定道)/池票/求知票不入闸。
// 测试池 GUC ops.ticket_filegate='off'（testutil AfterConnect——
// 夹具存量行语义正当径）；验闸例 SET LOCAL 'on' 事务内开，
// 断言毕 rollback 零残留。

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// filegateTry 事务内开闸试插一行工单——返回 tx 供调用方续查
// （视图断言须同事务见未提交行）或 rollback 收场。
func filegateTry(t *testing.T, pool *pgxpool.Pool, note, sem string) (pgx.Tx, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ops.ticket_filegate='on'"); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	var semArg any
	if sem != "" {
		semArg = sem
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,sem) VALUES('自我','工单','',$1,$2::jsonb)`,
		note, semArg)
	// Fatalf 中道断——tx 必收（ErrTxClosed 幂等，显式 rollback 后再
	// cleanup 触发亦无害）防连接泄漏挂 pool.Close。
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx, err
}

// filegateCommit 事务内开闸试插并提交——ops_event_chain advisory
// xact lock 随提交即释（tx 不落滚=并发插不互堵；提交行由共享径
// applyReset 下测清场）。返新行 id 供视图断言。
func filegateCommit(t *testing.T, pool *pgxpool.Pool, note string) int64 {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ops.ticket_filegate='on'"); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('自我','工单','',$1) RETURNING id`,
		note).Scan(&id); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return id
}

func filegateDeskState(t *testing.T, pool *pgxpool.Pool, id int64) (bool, *bool) {
	t.Helper()
	var workable bool
	var disp *bool
	if err := pool.QueryRow(context.Background(),
		`SELECT workable, dispatchable FROM ops_ticket_desk WHERE id=$1`, id).
		Scan(&workable, &disp); err != nil {
		t.Fatal(err)
	}
	return workable, disp
}

func TestDeskFilegateRejectsMalformed(t *testing.T) {
	_, pool := desklifeFixture(t)
	cases := []struct {
		label string
		note  string
		sem   string
		want  []string // 错文须含的缺件锚词
	}{
		// spec桩测①：机产票带三件无证=——立案即拒+反馈缺证=
		{"mech三件齐缺证", "工单/filegate-nocert: 某机制件——修法候选=甲/乙 被否方案=丙 取舍=甲", "",
			[]string{"ops_ticket_filegate", "证="}},
		// 机制词缺三件（证=在案仍拒——双闸各自独立）
		{"mech缺三件", "工单/filegate-mechbad: 某机制件单修法——证=fixture-70480", "",
			[]string{"ops_ticket_filegate", "三件"}},
		// 双缺——一条错载全缺件（起草员一次收全反馈）
		{"双缺", "工单/filegate-both: 某机制件直装", "",
			[]string{"ops_ticket_filegate", "证=", "三件"}},
	}
	for _, c := range cases {
		tx, err := filegateTry(t, pool, c.note, c.sem)
		if c.want == nil {
			t.Fatalf("%s: 桩表错位——拒绝表不许含豁免例", c.label)
		}
		if err == nil {
			tx.Rollback(context.Background())
			t.Fatalf("%s: 畸形票竟过闸——应拒", c.label)
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Fatalf("%s: 错文缺锚词 %q——实得: %v", c.label, w, err)
			}
		}
		tx.Rollback(context.Background())
	}
}

func TestDeskFilegateAdmitsCompliant(t *testing.T) {
	_, pool := desklifeFixture(t)
	// spec桩测②：双合票立案→入列可被领（闸开下过闸落账+投影可派）
	id := filegateCommit(t, pool,
		"工单/filegate-good: 某机制件——修法候选=甲/乙 被否方案=丙 取舍=甲 证=fixture-70480 级=P2 期限=24h")
	workable, disp := filegateDeskState(t, pool, id)
	if !workable || disp == nil || !*disp {
		t.Fatalf("双合票应可派: workable=%v disp=%v", workable, disp)
	}
	// 非机制词合形票同派（双闸只挡畸形不挡正常面）
	id2 := filegateCommit(t, pool, "工单/filegate-plain: 某管道件 证=fixture-70480 级=P2")
	workable, disp = filegateDeskState(t, pool, id2)
	if !workable || disp == nil || !*disp {
		t.Fatalf("非机制合形票应可派: workable=%v disp=%v", workable, disp)
	}
}

func TestDeskFilegateExemptAndOff(t *testing.T) {
	_, pool := desklifeFixture(t)
	// 豁免形集——闸开下照常落账（裁定道/池前缀/无派生前缀票）
	exempt := []struct {
		label   string
		note    string
		event   string
		sem     string
		wantRej bool // 归一后受闸例=true（余下豁免例=false）
	}{
		{"方向裁定道", "方向/filegate-adj: 待裁方向票无证", "工单", "", false},
		{"池前缀票", "池/filegate-pnote: 观察池件", "工单", "", false},
		{"无前缀票", "filegate-noprefix: 杂项记事无派生前缀", "工单", "", false},
		{"求知票形", "求知:digest-70480——发现词面派生测试", "工单", "", false},
		{"sem池判", "工单/filegate-sempool: 显式池判件无证", "工单", `{"pool":"true"}`, false},
		{"立案归一后形", "工单/filegate-lijian: 立案词归一后仍验", "立案", "", true},
	}
	for _, c := range exempt {
		tx, err := pool.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		if _, err := tx.Exec(context.Background(), "SET LOCAL ops.ticket_filegate='on'"); err != nil {
			t.Fatal(err)
		}
		var semArg any
		if c.sem != "" {
			semArg = c.sem
		}
		_, err = tx.Exec(context.Background(),
			`INSERT INTO ops_event(seat,event,ticket,note,sem) VALUES('自我',$1,'',$2,$3::jsonb)`,
			c.event, c.note, semArg)
		if c.wantRej {
			// 立案+工单前缀→ev_canonical 归一 '工单'→本闸验（无证应拒）
			if err == nil || !strings.Contains(err.Error(), "ops_ticket_filegate") {
				t.Fatalf("%s: 归一后工单形应受闸: err=%v", c.label, err)
			}
		} else if err != nil {
			t.Fatalf("%s: 豁免形被拒: %v", c.label, err)
		}
		tx.Rollback(context.Background())
	}
	// GUC off=存量行语义正当径：畸形票闸下放行但投影端双闸仍挡派发
	// （闸关≠派发闸关——视图判据 fin_0212/0349 独立存续）
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('自我','工单','', '工单/filegate-off: 闸下存量畸形件无证') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("GUC off 下畸形票应放行（存量行径）: %v", err)
	}
	var disp *bool
	if err := pool.QueryRow(context.Background(),
		`SELECT dispatchable FROM ops_ticket_desk WHERE id=$1`, id).Scan(&disp); err != nil {
		t.Fatal(err)
	}
	if disp != nil && *disp {
		t.Fatal("闸下存量畸形票竟 dispatchable——投影端双闸被绕")
	}
}
