package hunger

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

// O-70790①锚：签名→场景键机械抽取（canon 消费闸「同场景」对拍键）。
// 四签名族全形+无域键形归 nil（消费侧「未分类」桶，不硬塞票号冒充场景）。
func TestSigScenes(t *testing.T) {
	cases := []struct {
		sig  string
		want []string
	}{
		{"升件:资金闸:earn_stale_exec_open", []string{"资金闸"}},
		{"升件:写败:LIFECYCLE-HUNGER", []string{"写败"}},
		{"手感:esc-stale-triage", []string{"esc-stale-triage"}},
		{"手感:landq-starved", []string{"landq-starved"}},
		{"订单归因:manual_close", []string{"订单归因:manual_close"}},
		{"replay:hold_too_short:grid-x", []string{"replay"}},
		{"返修:T-0293", nil},
		{"收口偏离:T-1234", nil},
		{"裁决:T-5678", nil},
		{"异常:席X", nil},
		{"noscolon", nil},
		{"升件:", nil},
		{"", nil},
	}
	for _, c := range cases {
		if got := sigScenes(c.sig); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("sigScenes(%q)=%v want=%v", c.sig, got, c.want)
		}
	}
}

// O-70790①锚：pending 落库 numbers 载 scenes——升件簇载荷场景键在册。
func TestMinerDraftScenesLanded(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	seedOps(t, pool, "决策席", "升件", "T-07090", "canon场景键锚", "部署", "deploy_gate")
	seedOps(t, pool, "决策席", "升件", "T-07090", "canon场景键锚二", "部署", "deploy_gate")
	if _, err := s.MineLessons(ctx); err != nil {
		t.Fatalf("mine: %v", err)
	}
	var num []byte
	if err := pool.QueryRow(ctx, `SELECT numbers FROM fin_eng_lesson
		WHERE signature='升件:部署:deploy_gate'`).Scan(&num); err != nil {
		t.Fatalf("pending 行缺: %v", err)
	}
	var p minerPayload
	if err := json.Unmarshal(num, &p); err != nil {
		t.Fatalf("numbers 非机读: %v", err)
	}
	if !reflect.DeepEqual(p.Scenes, []string{"部署"}) {
		t.Fatalf("scenes 未落库: %+v", p.Scenes)
	}
}
