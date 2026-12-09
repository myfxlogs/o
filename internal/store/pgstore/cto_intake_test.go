package pgstore

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"o/internal/platform/testutil"
)

// TestOpsEscEconGateRestore —— 工单O-99540 验收①②：
//
//	①ops_esc() 三桶路由不回归（fin_0380）+ fin_0336 经济闸恢复且
//	  判据面与 escpost.EscGate 对齐（event IN('升件','候票')计数、
//	  scope='*'冷却豁免、缺键/读败=不启用 fail-open、crit不降火力）；
//	②ops_esc_pending 原8列语义不变+尾列 cluster_sig/first_seen/
//	  last_seen/hits=未销簇内聚合。
func TestOpsEscEconGateRestore(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM ops_event"); err != nil {
		t.Fatal(err)
	}
	esc := func(class, scope, prefix, detail string) *int64 {
		var id *int64
		if err := pool.QueryRow(ctx,
			`SELECT ops_esc('探测席','',$1,$2,$3,$4)`, class, scope, prefix, detail).Scan(&id); err != nil {
			t.Fatalf("ops_esc %s/%s: %v", class, scope, err)
		}
		return id
	}
	evtOf := func(id int64) string {
		var e string
		if err := pool.QueryRow(ctx, `SELECT event FROM ops_event WHERE id=$1`, id).Scan(&e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	cfg := func(k, v string) {
		if _, err := pool.Exec(ctx,
			`INSERT INTO app_config(key,value,updated_by) VALUES($1,$2::jsonb,'test')
			 ON CONFLICT (key) DO UPDATE SET value=$2::jsonb`, k, v); err != nil {
			t.Fatal("app_config:", err)
		}
	}

	// ── 三桶路由不回归：默认→候票；观测族类→观测；物理动作词→升件 ──
	idC := esc("econcls", "scpA", "pfx-cand", "工程缺陷候选")
	if idC == nil || evtOf(*idC) != "候票" {
		t.Fatalf("默认桶应=候票 got id=%v evt=%s", idC, func() string {
			if idC == nil {
				return "NULL"
			}
			return evtOf(*idC)
		}())
	}
	idO := esc("eval_pulse", "scpB", "pfx-obs", "机器经济域内循环")
	if idO == nil || evtOf(*idO) != "观测" {
		t.Fatalf("eval_pulse 应=观测")
	}
	idS := esc("econcls", "scpC", "pfx-own", "condreq 凭据待业主供")
	if idS == nil || evtOf(*idS) != "升件" {
		t.Fatalf("condreq 词应=升件")
	}

	// ── 24h 前缀同窗去重不回归（三事件族） ──
	if id := esc("econcls", "scpD", "pfx-cand", "同前缀再报"); id != nil {
		t.Fatal("同前缀24h内应去重 RETURN NULL")
	}

	// ── ①复火冷却恢复：同 class+scope 窗内未销行→第二报 NULL ──
	cfg("esc.cooldown_seconds.econcd", "3600")
	c1 := esc("econcd", "scpX", "pfx-cd1", "首报")
	if c1 == nil {
		t.Fatal("冷却类首报应落行")
	}
	if id := esc("econcd", "scpX", "pfx-cd2", "复火同scope"); id != nil {
		t.Fatal("冷却窗内同class+scope复火应被闸 RETURN NULL")
	}
	// scope='*' 聚合档冷却豁免（Go 同判）
	if id := esc("econcd", "*", "pfx-cd3", "聚合档"); id == nil {
		t.Fatal("scope='*' 应豁免冷却落行")
	}
	// 未配键类不受冷却闸（crit 不降火力）
	if id := esc("nocdcls", "scpY", "pfx-cd4", "无键类"); id == nil {
		t.Fatal("未配 cooldown 键类应放行")
	}

	// ── ②日预算恢复：event IN('升件','候票') 计数对齐 Go ──
	cfg("esc.budget.econbg", "1")
	b1 := esc("econbg", "scpP", "pfx-bg1", "预算内首报")
	if b1 == nil {
		t.Fatal("预算=1 首报应落行")
	}
	if id := esc("econbg", "scpQ", "pfx-bg2", "预算外二报"); id != nil {
		t.Fatal("日预算=1 已耗应闸 RETURN NULL（异scope同class同样计数）")
	}
	// 观测桶不占预算账：eval_pulse 观测行不计入 econbg（类不同本不撞，
	//   改验观测桶自身不被预算闸误伤——观测行 event 不入计数面）
	var obsN int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='观测' AND esc_class='eval_pulse'`).Scan(&obsN); err != nil {
		t.Fatal(err)
	}
	if obsN != 1 {
		t.Fatalf("观测桶应落1行 got %d", obsN)
	}

	// ── ②ops_esc_pending 尾列聚合：簇内 first/last/hits ──
	if _, err := pool.Exec(ctx, "DELETE FROM ops_event"); err != nil {
		t.Fatal(err)
	}
	var e1, e2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,note,esc_class,esc_scope,ts)
		VALUES('探测席','升件','桩升件A——根因#88001','c1','s1', now()-interval '3 hours') RETURNING id`).Scan(&e1); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,note,esc_class,esc_scope,ts)
		VALUES('探测席','升件','桩升件B——根因#88001','c2','s2', now()-interval '1 hours') RETURNING id`).Scan(&e2); err != nil {
		t.Fatal(err)
	}
	var sig *string
	var fs, ls *string
	var hits int64
	var val int
	if err := pool.QueryRow(ctx, `SELECT cluster_sig, first_seen::text, last_seen::text, hits, valence
		FROM ops_esc_pending WHERE id=$1`, e2).Scan(&sig, &fs, &ls, &hits, &val); err != nil {
		t.Fatalf("pending 尾列读: %v", err)
	}
	if sig == nil || *sig != "88001" {
		t.Fatalf("cluster_sig=%v 应=88001", sig)
	}
	if hits != 2 {
		t.Fatalf("hits=%d 应=2（簇内未销成员数）", hits)
	}
	if fs == nil || ls == nil || *fs >= *ls {
		t.Fatalf("first/last 序失守 fs=%v ls=%v", fs, ls)
	}
	// 单簇行 hits=1 cluster_sig=NULL
	var solo int64
	if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,note,esc_class,esc_scope)
		VALUES('探测席','升件','桩升件无签','c3','s3') RETURNING id`).Scan(&solo); err != nil {
		t.Fatal(err)
	}
	var sh *string
	var shits int64
	if err := pool.QueryRow(ctx, `SELECT cluster_sig, hits FROM ops_esc_pending WHERE id=$1`, solo).Scan(&sh, &shits); err != nil {
		t.Fatal(err)
	}
	if sh != nil || shits != 1 {
		t.Fatalf("无签簇应 cluster_sig=NULL hits=1 got sig=%v hits=%d", sh, shits)
	}
	// 原8列语义不破：valence 仍在、age_s 仍在
	if val <= 0 {
		t.Fatalf("valence=%d 应>0（原列语义不破）", val)
	}
}

// TestOpsCtoIntakePGSemantics —— 工单O-99540 验收③-⑩：
//
//	ops_cto_triage 闭集/幂等/advisory/不误销/分层禁则/desk复活闸 +
//	sem_matrix 放行 + ops_cto_intake 三lane/聚合/销源读取。
func TestOpsCtoIntakePGSemantics(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM ops_event"); err != nil {
		t.Fatal(err)
	}
	triage := func(tt string, id int64, tri string, payload string) (int64, error) {
		var rid int64
		err := pool.QueryRow(ctx,
			`SELECT ops_cto_triage($1,$2,$3,$4::jsonb)`, tt, id, tri, payload).Scan(&rid)
		return rid, err
	}
	mustTriage := func(tt string, id int64, tri, payload string) int64 {
		rid, err := triage(tt, id, tri, payload)
		if err != nil {
			t.Fatalf("triage %s/%d/%s 败: %v", tt, id, tri, err)
		}
		return rid
	}
	insEsc := func(note string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,note,esc_class,esc_scope)
			VALUES('探测席','升件',$1,'ctointake_t','scp') RETURNING id`, note).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insHou := func(cls, scp, note string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,note,esc_class,esc_scope)
			VALUES('探测席','候票',$1,$2,$3) RETURNING id`, note, cls, scp).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insDesk := func(note string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('唤知席','工单','','工单桩——'||$1) RETURNING id`, note).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insDisp := func(note string) {
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('处置席','处置','ctointake',$1)`, note); err != nil {
			t.Fatal("处置桩:", err)
		}
	}
	pendingHas := func(id int64) bool {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ops_esc_pending WHERE id=$1)`, id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// ── ③同键幂等：同参两调返同 id，行数=1；并发同键串行同果 ──
	escA := insEsc("升件桩A——分诊靶")
	r1 := mustTriage("esc", escA, "cto_auto", `{"evidence":"ev-a","next":"do-a","level":2}`)
	r2 := mustTriage("esc", escA, "cto_auto", `{"evidence":"ev-a","next":"do-a","level":2}`)
	if r1 != r2 {
		t.Fatalf("同键幂等失守 r1=%d r2=%d", r1, r2)
	}
	var nTri int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE seat='CTO' AND event='处置' AND ticket='ctointake'`).Scan(&nTri); err != nil {
		t.Fatal(err)
	}
	if nTri != 1 {
		t.Fatalf("幂等应只落1行 got %d", nTri)
	}
	// act 投影：sem.act='triage' 经触发器入 ops_event_act（不直写）
	var actRel int64
	var actKind string
	if err := pool.QueryRow(ctx, `SELECT rel, act FROM ops_event_act
		WHERE id=$1 AND act='triage'`, r1).Scan(&actRel, &actKind); err != nil {
		t.Fatalf("triage act 投影缺席: %v", err)
	}
	if actRel != escA {
		t.Fatalf("act.rel=%d 应=目标id %d", actRel, escA)
	}
	// 并发同键：advisory xact lock 串行——全返同 id
	var wg sync.WaitGroup
	ids := make([]int64, 4)
	errs := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ids[i], errs[i] = triage("esc", escA, "cto_auto", `{"evidence":"ev-a","next":"do-a","level":2}`)
		}(i)
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil {
			t.Fatalf("并发triage[%d]: %v", i, errs[i])
		}
		if ids[i] != r1 {
			t.Fatalf("并发同键应同 id got[%d]=%d want=%d", i, ids[i], r1)
		}
	}
	// 异参=新分诊行（sem 不同不幂等吞）
	r3 := mustTriage("esc", escA, "cto_auto", `{"evidence":"ev-a2","next":"do-a"}`)
	if r3 == r1 {
		t.Fatal("异 evidence 应落新行非幂等")
	}

	// ── ④分诊不误销源：cto_auto/noise_duplicate 后升件仍在 pending ──
	escB := insEsc("升件桩B——noise靶")
	mustTriage("esc", escB, "noise_duplicate", `{"evidence":"dup-of-A"}`)
	if !pendingHas(escB) {
		t.Fatal("noise_duplicate 分诊误销了源升件——禁自动销源被破")
	}
	if !pendingHas(escA) {
		t.Fatal("cto_auto 分诊误销了源升件")
	}

	// ── ⑤闭集/必填闸 loud 拒 ──
	if _, err := triage("esc", escA, "noise_duplicate", `{}`); err == nil {
		t.Fatal("noise_duplicate 缺 evidence 应拒")
	}
	if _, err := triage("esc", escA, "owner_redline", `{"evidence":"x"}`); err == nil {
		t.Fatal("owner_redline 缺 escalate_to 应拒")
	}
	if _, err := triage("esc", escA, "bogus_triage", `{"evidence":"x"}`); err == nil {
		t.Fatal("非法 triage 应拒")
	}
	if _, err := triage("bogus_type", escA, "cto_auto", `{"evidence":"x"}`); err == nil {
		t.Fatal("非法 target_type 应拒")
	}
	if _, err := triage("hou", 99999999, "cto_auto", `{"evidence":"x"}`); err == nil {
		t.Fatal("不存在 hou 目标应拒")
	}
	// 误销防线：evidence 含三前缀引证形拒；note 字段含 #数字 拒
	if _, err := triage("esc", escA, "cto_auto", `{"evidence":"见工单#12345"}`); err == nil {
		t.Fatal("evidence 含 工单# 引证形应拒")
	}
	if _, err := triage("esc", escA, "cto_auto", `{"evidence":"x","reason":"参见#999"}`); err == nil {
		t.Fatal("reason 含 #<digits> 应拒（入note误销面）")
	}

	// ── ⑥sem_matrix：CTO 分诊前缀放行 / generic 处置拒 ──
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('CTO','处置','ctointake','分诊 esc:1 cto_auto — 矩阵放行桩')`); err != nil {
		t.Fatalf("CTO 分诊前缀应过矩阵: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('CTO','处置','ctointake','普通处置无分诊前缀')`); err == nil {
		t.Fatal("CTO generic 处置应被 sem_matrix 拒")
	}

	// ── ⑦三 lane 入 view + ⑧聚合 ──
	hou1 := insHou("engcls", "sc1", "候票桩一")
	insHou("engcls", "sc1", "候票桩二")
	insHou("othercls", "sc9", "候票桩三——异键")
	desk1 := insDesk("desk靶一")
	type row struct {
		source, dk, state, triage string
		hits                      int64
		fs, ls                    string
	}
	rows, err := pool.Query(ctx, `SELECT source, dedupe_key, state,
		COALESCE(triage,''), hits, first_seen::text, last_seen::text
		FROM ops_cto_intake`)
	if err != nil {
		t.Fatal("intake view:", err)
	}
	defer rows.Close()
	byDK := map[string]row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.source, &r.dk, &r.state, &r.triage, &r.hits, &r.fs, &r.ls); err != nil {
			t.Fatal(err)
		}
		byDK[r.dk] = r
	}
	if len(byDK) < 4 {
		t.Fatalf("intake lane 数不足 got %d", len(byDK))
	}
	// hou 聚合：engcls:sc1 两行折一键 hits=2
	hr, ok := byDK["hou:engcls:sc1"]
	if !ok || hr.source != "hou" || hr.hits != 2 {
		t.Fatalf("hou 聚合失守 %+v", hr)
	}
	if hr.fs >= hr.ls {
		t.Fatalf("hou first/last 序失守 %s %s", hr.fs, hr.ls)
	}
	if _, ok := byDK["hou:othercls:sc9"]; !ok {
		t.Fatal("hou 异键应独立成行")
	}
	// esc lane：escA 已 cto_auto 分诊→state=triaged；escB noise→closed
	er, ok := byDK[fmt.Sprintf("esc:%d", escA)]
	if !ok {
		t.Fatal("esc lane 缺席")
	}
	if er.state != "triaged" || er.triage != "cto_auto" {
		t.Fatalf("esc 分诊态派生失守 %+v", er)
	}
	eb, ok := byDK[fmt.Sprintf("esc:%d", escB)]
	if !ok || eb.state != "closed" {
		t.Fatalf("noise_duplicate 应 state=closed got %+v", eb)
	}
	// desk lane
	dk := fmt.Sprintf("desk:%d", desk1)
	dr, ok := byDK[dk]
	if !ok || dr.source != "desk" {
		t.Fatalf("desk lane 缺席 %+v", dr)
	}
	// 未分诊 desk state=open
	if dr.state != "open" {
		t.Fatalf("未分诊 desk 应 open got %s", dr.state)
	}

	// ── ⑨候票#id 销源关闭读取 ──
	insDisp(fmt.Sprintf("候票#%d 销——工程修复在案", hou1))
	rows2, err := pool.Query(ctx, `SELECT state FROM ops_cto_intake WHERE dedupe_key='hou:engcls:sc1'`)
	if err != nil {
		t.Fatal(err)
	}
	var st string
	if rows2.Next() {
		if err := rows2.Scan(&st); err != nil {
			t.Fatal(err)
		}
	}
	rows2.Close()
	if st != "closed" {
		t.Fatalf("候票#id销后 hou 聚合应 state=closed got %q", st)
	}

	// ── ⑩desk receipt/closed 缺省拒 + reopen 放行 ──
	deskR := insDesk("desk靶receipt")
	insDisp(fmt.Sprintf("工单#%d 回执——验收收讫", deskR))
	if _, err := triage("desk", deskR, "cto_auto", `{"evidence":"x"}`); err == nil {
		t.Fatal("有效 receipt desk 缺省应拒")
	}

	// ── ⑩b desk receipt→intake state=closed（O-99680 幽灵open根修锚：
	// 写闸 receipt 终态 vs 读面 open 判据漂移——读面对齐后 receipt 案
	// 归 closed 态不再产「看得见分不了」的 open/null；须在 reopen
	// 分诊前断——分诊行自身 act='note' 翻 latest 后 receipt 不再是
	// 末态，view/写闸同归「可分诊」一致态）──
	qDKState := func(dk string) string {
		var s string
		if err := pool.QueryRow(ctx,
			`SELECT state FROM ops_cto_intake WHERE dedupe_key=$1`, dk).Scan(&s); err != nil {
			t.Fatalf("intake state %s: %v", dk, err)
		}
		return s
	}
	if st := qDKState(fmt.Sprintf("desk:%d", deskR)); st != "closed" {
		t.Fatalf("receipt desk intake 应 state=closed got %s", st)
	}
	mustTriage("desk", deskR, "cto_auto", `{"evidence":"x","reopen":true,"reopen_reason":"误收口重审"}`)
	if st := qDKState(fmt.Sprintf("desk:%d", deskR)); st != "triaged" {
		t.Fatalf("reopen 分诊后 desk 应 state=triaged（读写一致复活）got %s", st)
	}
	// receipt 后 reopen act 翻 latest → 回 open（与写闸 reopen 同判据不误伤）
	deskRR := insDesk("desk靶receipt复开")
	insDisp(fmt.Sprintf("工单#%d 回执——验收收讫", deskRR))
	insDisp(fmt.Sprintf("工单#%d 复开——误收口重审", deskRR))
	if st := qDKState(fmt.Sprintf("desk:%d", deskRR)); st != "open" {
		t.Fatalf("reopen 后 desk 应回 open got %s", st)
	}
	deskC := insDesk("desk靶closed")
	insDisp(fmt.Sprintf("工单#%d 销——完结", deskC))
	if _, err := triage("desk", deskC, "cto_auto", `{"evidence":"x"}`); err == nil {
		t.Fatal("closed desk 缺省应拒")
	}
	// reopen=true 无理由仍拒
	if _, err := triage("desk", deskC, "cto_auto", `{"evidence":"x","reopen":true}`); err == nil {
		t.Fatal("reopen=true 无 reopen_reason 应拒")
	}
}
