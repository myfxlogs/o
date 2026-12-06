package hunger

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// O-70270 桩测（票桌产销平衡——洪峰桩三断言+死线回收+裁决归位）：
// ①洪峰：12 张证票>capacity8 + 12 张普查引用票（各持独立升件锚防
//   birth_gate 判重）→断言A dispatchable≤capacity∧=min(eligible,cap)；
//   断言B 普查票 tier='pool'∧in_pool∧¬workable（池正确承接不进桌）；
//   断言C dispatch_rank 1..12 连续∧落选票 in_pool（竞价注记完整）。
// ②升格：池票处置「升格作业票」→promoted∧tier='desk'∧入 w 候 rank。
// ③认领死线：认领期限=1h 票龄 2h →claimed=false 自动回桌；
//   接票[接票:O-N]→act='claim' 死线内 claimed=true；deskClaimReclaim
//   落簿记行且二次拍去重不重复。
// ④裁决归位：方向票 tier='adjudication'∧rulable∧¬workable，
//   adj_deadline≈filed+7d∧adj_owner 明载；超期→deskAdjOverdue 升件。

func seedCensusEsc(t *testing.T, pool *pgxpool.Pool, scope string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		 VALUES('探测席','升件','','venue_inst_new 桩洪峰','venue_inst_new',$1)
		 RETURNING id`, scope).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// deskRow 票面七列快照——dispatchable 对非 workable 层恒 false 非 NULL
// （workable 布尔永不空，dispatchable=workable∧… 假即假）。
func deskRow(t *testing.T, pool *pgxpool.Pool, id int64) (tier string, workable, claimed, promoted, inapool bool, rank *int, disp bool) {
	t.Helper()
	var r *int
	var d *bool
	err := pool.QueryRow(context.Background(),
		`SELECT tier, workable, claimed, promoted, in_pool, dispatch_rank, dispatchable
		   FROM ops_ticket_desk WHERE id=$1`, id).
		Scan(&tier, &workable, &claimed, &promoted, &inapool, &r, &d)
	if err != nil {
		t.Fatal(err)
	}
	if d != nil {
		disp = *d
	}
	return tier, workable, claimed, promoted, inapool, r, disp
}

func TestTicketDeskBalanceFloodSpike(t *testing.T) {
	_, pool := desklifeFixture(t)
	ctx := context.Background()

	// 桩①：12 张证票（级同期限同→rank 按 id 序=立案序）
	var workIDs []int64
	for i := 0; i < 12; i++ {
		id := seedDesklifeTicket(t, pool,
			fmt.Sprintf("工单/spike-%02d: 洪峰桩证=在案 级=P2 期限=24h", i), 0)
		workIDs = append(workIDs, id)
	}
	// 桩②：12 张普查引用票——各持独立 venue_inst_new 升件锚
	// （同锚会被 birth_gate 判重追行——84 洪峰实形=逐件独立锚）
	var poolIDs []int64
	for i := 0; i < 12; i++ {
		esc := seedCensusEsc(t, pool, fmt.Sprintf("okx:FAKE%d", i))
		id := seedDesklifeTicket(t, pool,
			fmt.Sprintf("工单/census-%02d: 普查处置 升件#%d 证=在案 级=P2 期限=24h", i, esc), 0)
		poolIDs = append(poolIDs, id)
	}

	// 断言A：桌不超容量——dispatchable≤capacity(8) 且=竞价胜者数
	var cap, disp, poolTier, poolIn, poolWorkable int
	if err := pool.QueryRow(ctx,
		`SELECT (SELECT (value)::int FROM app_config WHERE key='ticket_desk.capacity'),
		        count(*) FILTER (WHERE dispatchable),
		        count(*) FILTER (WHERE tier='pool'),
		        count(*) FILTER (WHERE in_pool),
		        count(*) FILTER (WHERE tier='pool' AND workable)
		   FROM ops_ticket_desk WHERE closed IS NOT TRUE`).
		Scan(&cap, &disp, &poolTier, &poolIn, &poolWorkable); err != nil {
		t.Fatal(err)
	}
	if cap != 8 {
		t.Fatalf("capacity 键=%d want 8", cap)
	}
	if disp > cap {
		t.Fatalf("断言A败：dispatchable=%d 超 capacity=%d", disp, cap)
	}
	if disp != cap {
		t.Fatalf("断言A补：12 张证票应满额上桌 dispatchable=%d want %d", disp, cap)
	}
	// 断言B：池正确承接——普查票全 tier='pool'∧in_pool∧¬workable∧¬dispatchable
	if poolTier != 12 || poolIn < 12 || poolWorkable != 0 {
		t.Fatalf("断言B败：poolTier=%d in_pool=%d poolWorkable=%d（want 12/≥12/0）",
			poolTier, poolIn, poolWorkable)
	}
	for _, id := range poolIDs {
		tier, workable, _, _, inapool, rank, disp := deskRow(t, pool, id)
		if tier != "pool" || workable || !inapool || rank != nil || disp {
			t.Fatalf("断言B票面：id=%d tier=%s workable=%v in_pool=%v rank=%v disp=%v",
				id, tier, workable, inapool, rank, disp)
		}
	}
	// 断言C：竞价注记完整——12 张证票 rank=1..12 连续，9..12 落选 in_pool
	seen := map[int]bool{}
	for i, id := range workIDs {
		_, workable, _, _, inapool, rank, disp := deskRow(t, pool, id)
		if !workable {
			t.Fatalf("断言C票面：id=%d 不 workable", id)
		}
		if rank == nil {
			t.Fatalf("断言C票面：id=%d 无 dispatch_rank（证=在案应入 w）", id)
		}
		seen[*rank] = true
		wantDisp := i < cap // rank 按 id 序=立案序
		if disp != wantDisp {
			t.Fatalf("断言C票面：id=%d rank=%d disp=%v want %v", id, *rank, disp, wantDisp)
		}
		if !wantDisp && !inapool {
			t.Fatalf("断言C票面：id=%d 落选未标 in_pool", id)
		}
	}
	for r := 1; r <= 12; r++ {
		if !seen[r] {
			t.Fatalf("断言C票面：rank=%d 缺（1..12 应连续）", r)
		}
	}

	// 桩③：池票升格——promote act 翻 desk+入 w 候 rank
	victim := poolIDs[0]
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('自我','处置','工单',$1)`,
		fmt.Sprintf("工单#%d 升格作业票——普查价值裁定上桌", victim)); err != nil {
		t.Fatal(err)
	}
	tier, workable, _, promoted, _, rank, _ := deskRow(t, pool, victim)
	if tier != "desk" || !workable || !promoted {
		t.Fatalf("升格票面：tier=%s workable=%v promoted=%v（want desk/true/true）",
			tier, workable, promoted)
	}
	if rank == nil {
		t.Fatalf("升格票面：promoted 应免证入 w——rank=nil")
	}
}

func TestTicketDeskClaimDeadline(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()

	// 票A：票龄 12h，认领行龄 2h+认领期限=1h——死线已逾→claimed=false
	// 自动回桌（claim act ts 须>filed_ts——票须先立后领）
	ida := seedDesklifeTicket(t, pool, "工单/claim-exp: 死线回收桩 证=在案 级=P2 期限=24h", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工席','认领','','工单#' || $1 || ' 认领:开修——unit=u-old 认领期限=1h',
		        now()-interval '2 hours')`, fmt.Sprint(ida)); err != nil {
		t.Fatal(err)
	}
	// 票B：接票[接票:O-N] 新鲜——act='claim' 死线内 claimed=true
	idb := seedDesklifeTicket(t, pool, "工单/claim-fresh: 接票桩 证=在案 级=P2 期限=24h", 0)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','接票',$1,$2)`,
		fmt.Sprintf("O-%d", idb),
		fmt.Sprintf("[接票:O-%d] seat=施工席 wt=w-test——claim_ticket机械闸(O-69800)", idb)); err != nil {
		t.Fatal(err)
	}
	// 票C：票龄 12h，接票行龄 9h>缺省8h——死线已逾回桌
	idc := seedDesklifeTicket(t, pool, "工单/claim-old: 接票超龄桩 证=在案 级=P2 期限=24h", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工席','接票',$1,$2,now()-interval '9 hours')`,
		fmt.Sprintf("O-%d", idc),
		fmt.Sprintf("[接票:O-%d] seat=施工席 wt=w-old——claim_ticket机械闸(O-69800)", idc)); err != nil {
		t.Fatal(err)
	}

	_, workableA, claimedA, _, _, _, _ := deskRow(t, pool, ida)
	if claimedA || !workableA {
		t.Fatalf("死线回收票面：claimed=%v workable=%v（want false/true——1h死线2h龄应回桌）",
			claimedA, workableA)
	}
	_, workableB, claimedB, _, _, _, _ := deskRow(t, pool, idb)
	if !claimedB || workableB {
		t.Fatalf("接票新鲜票面：claimed=%v workable=%v（want true/false——接票→claim 死线内）",
			claimedB, workableB)
	}
	_, workableC, claimedC, _, _, _, _ := deskRow(t, pool, idc)
	if claimedC || !workableC {
		t.Fatalf("接票超龄票面：claimed=%v workable=%v（want false/true——9h>8h缺省死线）",
			claimedC, workableC)
	}
	// act 解析实证：接票行 act='claim' rel=票id
	var act string
	var rel int64
	if err := pool.QueryRow(ctx,
		`SELECT a.act, a.rel FROM ops_event_act a JOIN ops_event e ON e.id=a.id
		  WHERE e.event='接票' AND e.ticket=$1`, fmt.Sprintf("O-%d", idb)).
		Scan(&act, &rel); err != nil {
		t.Fatalf("接票 act 投影缺：%v", err)
	}
	if act != "claim" || rel != idb {
		t.Fatalf("接票 act=%s rel=%d（want claim/%d）", act, rel, idb)
	}

	// deskClaimReclaim：claim_until 逾期票（A/C）落簿记行一次/claim代
	if err := s.deskClaimReclaim(ctx); err != nil {
		t.Fatal(err)
	}
	reclaimCnt := func(id int64) int {
		var n int
		pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event WHERE event='处置'
			  AND note ~ '认领死线逾期回收' AND note ~ ('工单#'||$1||'([^0-9]|$)')`,
			fmt.Sprint(id)).Scan(&n)
		return n
	}
	if reclaimCnt(ida) != 1 || reclaimCnt(idc) != 1 || reclaimCnt(idb) != 0 {
		t.Fatalf("回收簿记：A=%d C=%d B=%d（want 1/1/0——B死线内不收）",
			reclaimCnt(ida), reclaimCnt(idc), reclaimCnt(idb))
	}
	// 簿记行载原认领席+claim#锚
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='处置'
		  AND note ~ '认领死线逾期回收' AND note ~ ('工单#'||$1||'([^0-9]|$)')
		  ORDER BY id DESC LIMIT 1`, fmt.Sprint(ida)).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`claim#\d+`).MatchString(note) ||
		!regexp.MustCompile(`原认领席=施工席`).MatchString(note) {
		t.Fatalf("回收簿记缺锚：%s", note)
	}
	// 二次拍去重不重复
	if err := s.deskClaimReclaim(ctx); err != nil {
		t.Fatal(err)
	}
	if reclaimCnt(ida) != 1 {
		t.Fatalf("回收去重败：二次拍=%d want 1", reclaimCnt(ida))
	}
}

func TestTicketDeskAdjudicationQueue(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()

	// 方向票：tier='adjudication'∧rulable∧¬workable，死期=last_active+7d
	dirID := seedDesklifeTicket(t, pool,
		"方向/grid-revive: 网格族复活评估——判=占用率回升 验收=paper净值曲线 级=P2 期限=168h", 0)
	tier, workable, _, _, inapool, rank, disp := deskRow(t, pool, dirID)
	if tier != "adjudication" || workable || rank != nil || disp || inapool {
		t.Fatalf("方向票面：tier=%s workable=%v rank=%v disp=%v in_pool=%v（want adjudication/false/nil/false/false）",
			tier, workable, rank, disp, inapool)
	}
	var rulable bool
	var adjdl *time.Time
	var owner *string
	if err := pool.QueryRow(ctx,
		`SELECT rulable, adj_deadline, adj_owner FROM ops_ticket_desk WHERE id=$1`, dirID).
		Scan(&rulable, &adjdl, &owner); err != nil {
		t.Fatal(err)
	}
	if !rulable {
		t.Fatalf("方向票 rulable=false——裁决队列漏收")
	}
	if adjdl == nil || time.Until(*adjdl) < 6*24*time.Hour || time.Until(*adjdl) > 8*24*time.Hour {
		t.Fatalf("adj_deadline=%v——want ≈last_active+7d", adjdl)
	}
	if owner == nil || *owner != "目标发起器官" {
		t.Fatalf("adj_owner=%v——want 目标发起器官（自我席立案）", owner)
	}

	// 止血票同归裁决队列
	hemoID := seedDesklifeTicket(t, pool, "止血/okx-margin: 保证金逼近预警——判=强平风险 验收=margin_ratio>0.5 级=P1", 0)
	if tier2, _, _, _, _, _, _ := deskRow(t, pool, hemoID); tier2 != "adjudication" {
		t.Fatalf("止血票 tier=%s——want adjudication", tier2)
	}

	// 逾期升件：8d 前立案方向票（last_active=filed→adj_deadline=1d 前）
	oldDir := seedDesklifeTicket(t, pool,
		"方向/old-anchor: 陈旧方向锚——判=验收 级=P3 期限=720h", 8)
	if err := s.deskAdjOverdue(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskAdjOverdueEscClass, fmt.Sprint(oldDir)); n != 1 {
		t.Fatalf("adj_overdue 升件数=%d want 1（id=%d）", n, oldDir)
	}
	// 新鲜方向票不升件（adj_deadline 未逾）
	if n := desklifeEscCount(t, pool, deskAdjOverdueEscClass, fmt.Sprint(dirID)); n != 0 {
		t.Fatalf("新鲜方向票误升 adj_overdue=%d", n)
	}
	// 二次拍 24h 窗去重不重复
	if err := s.deskAdjOverdue(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, deskAdjOverdueEscClass, fmt.Sprint(oldDir)); n != 1 {
		t.Fatalf("adj_overdue 去重败：二次拍=%d want 1", n)
	}

	// 升格翻回：方向票 promote→tier='desk'（消费面 tkind∨promoted 已放宽）
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('自我','处置','工单',$1)`,
		fmt.Sprintf("工单#%d 升格作业票——裁决转施工：落地网格复活 paper 实现", dirID)); err != nil {
		t.Fatal(err)
	}
	if tier3, workable3, _, promoted3, _, rank3, _ := deskRow(t, pool, dirID); tier3 != "desk" || !workable3 || !promoted3 || rank3 == nil {
		t.Fatalf("方向票升格票面：tier=%s workable=%v promoted=%v rank=%v",
			tier3, workable3, promoted3, rank3)
	}
}
