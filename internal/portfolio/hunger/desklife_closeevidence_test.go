package hunger

import (
	"context"
	"strings"
	"testing"
)

// O-71000（审计/1206-closure-review RED 锚毕业）：desklife 自动销票行
// 必须自载可核锚——runbook②销案载证律=「已修→commit/部署 sha；已愈→
// 复查实数」，机械销不是免证档。交付实据销 note 至少携带本次
// ticketLandState 采纳的支尖全 sha（落地尖=<40hex>），下游审计凭销案行
// 即可回放哪一尖/哪行落地账；后续修复可再补回执#id/merge/deploy 行号。
// 两案分列：①字面配对 landTip=票面 sha（落地件尖=同值）；②祖先配对
// （rebase/merge 移位）landTip=簿记尖全 sha=采纳支尖实证，非票面 sha。

func TestDesklifeCloseNoteCarriesLandedSha(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/audit-close-evidence: 自动销案证据锚", 1)
	tip := "abcdef1234567890abcdef1234567890abcdef12"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','完工','', $1)`,
		"完工回执：支已推 O-"+itoa(id)+" @ sha="+tip); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落成 支=fix/x 尖="+tip+" merge=ffff00001111——deploy_watch接力"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='处置'
		 AND note ~ ('工单#'||$1||'([^0-9]|$)') AND note LIKE '%交付实据销%'
		 ORDER BY id DESC LIMIT 1`, itoa(id)).Scan(&note); err != nil {
		t.Fatalf("交付实据销行缺: %v", err)
	}
	if !strings.Contains(note, "落地尖="+tip) {
		t.Fatalf("自动销案行缺支尖全sha可核锚: %q（望含 落地尖=%s）", note, tip)
	}
}

func TestDesklifeCloseNoteAncestorTip(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	defer func() {
		desklifeGitFn = defaultDesklifeGit
		desklifeAncestorFn = defaultDesklifeAncestor
	}()

	// rebase/merge 移位：票面 sha=X，簿记尖=Y（X≠Y，落地行只载 Y）——
	// 祖先证成销，销案行落地尖应=采纳支尖 Y（簿记尖全 sha）非票面 X。
	id := seedDesklifeTicket(t, pool, "工单/ancestor-close-evidence: 祖先配对销案锚", 1)
	tipX := "1111111111111111111111111111111111111111"
	landY := "2222222222222222222222222222222222222222"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工','施工收口','O-'||$1, $2)`,
		itoa(id),
		"[施工收口:O-"+itoa(id)+"] @ sha="+tipX+" 支=fix/x——收口报"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落成 尖="+landY+" merge=ff实证 直部署——某件交付"); err != nil {
		t.Fatal(err)
	}
	desklifeGitFn = func(context.Context) bool { return true }
	desklifeAncestorFn = func(_ context.Context, anc, desc string) (bool, error) {
		return anc == tipX && desc == landY, nil
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='处置'
		 AND note ~ ('工单#'||$1||'([^0-9]|$)') AND note LIKE '%交付实据销%'
		 ORDER BY id DESC LIMIT 1`, itoa(id)).Scan(&note); err != nil {
		t.Fatalf("祖先配对销行缺: %v", err)
	}
	if !strings.Contains(note, "落地尖="+landY) {
		t.Fatalf("祖先配对销案行缺采纳支尖锚: %q（望含 落地尖=%s）", note, landY)
	}
}
