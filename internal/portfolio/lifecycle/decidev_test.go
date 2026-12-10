package lifecycle

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
)

// O-99830 决策时点证据快照锚：eval 原文（z/mom/net_apr/last_bar_ts/
// signal_age*）+提案态+entryCondition 判词+宏观窗判词/当日事件全载——
// reason_kv.decision_evidence 自证决策依据，不再靠外键回查时点态。
func TestDecisionEvidence(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	r := &Runner{pool: pool}

	inst := "EVD-TEST-USDT-SWAP"
	ev := `{"z":1.7,"mom":0.12,"net_apr":0.96,"last_bar_ts":"2026-12-08T16:00:00Z",
		"signal_age_bars":1,"signal_age_known":true,"onset_max_age_bars":1}`
	var eid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,
		net_apr,verdict,legs,evidence) VALUES($1,'dir_perp_mom','short_perp',0.96,
		'proposed','{}',$2::jsonb) RETURNING id`, inst, ev).Scan(&eid); err != nil {
		t.Fatal("eval 夹具:", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,
		state,net_apr) VALUES($1,$2,'short_perp','fin_armed',0.96)`, eid, inst); err != nil {
		t.Fatal("proposal 夹具:", err)
	}
	// 宏观事件：今日 UTC 正午——恒在「当日事件清单」面（时刻裁决值不参判）。
	noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO md_macro_event_ts(event_key,kind,title,
		src_date,source,event_ts) VALUES('evdtest|fomc','fomc','EVD Test FOMC',
		'12-10-2026','ffcal',$1)
		ON CONFLICT (event_key) DO UPDATE SET event_ts=EXCLUDED.event_ts`, noon); err != nil {
		t.Fatal("macro 夹具:", err)
	}

	snap := r.decisionEvidence(ctx, OpenSpec{StrategyRef: 1, Venue: "okx",
		InstID: inst, Direction: "short_perp", Template: "dir_perp_mom",
		NotionalUSD: 100}, "信号续存")
	if len(snap) == 0 {
		t.Fatal("快照组败=nil")
	}
	var m map[string]any
	if err := json.Unmarshal(snap, &m); err != nil {
		t.Fatalf("快照非 JSON: %v", err)
	}
	if m["entry_condition"] != "信号续存" {
		t.Fatalf("entryCondition 判词未载: %+v", m["entry_condition"])
	}
	evj, _ := m["eval"].(map[string]any)
	if evj == nil || evj["verdict"] != "proposed" {
		t.Fatalf("eval 判词缺: %+v", m["eval"])
	}
	evraw, _ := evj["evidence"].(map[string]any)
	for _, k := range []string{"z", "mom", "net_apr", "last_bar_ts",
		"signal_age_bars", "signal_age_known", "onset_max_age_bars"} {
		if _, ok := evraw[k]; !ok {
			t.Fatalf("eval.evidence 缺键 %s: %+v", k, evraw)
		}
	}
	pj, _ := m["proposal"].(map[string]any)
	if pj == nil || pj["state"] != "fin_armed" {
		t.Fatalf("proposal 态缺: %+v", m["proposal"])
	}
	mg, _ := m["macro_gate"].(map[string]any)
	if mg == nil {
		t.Fatal("macro_gate 缺")
	}
	if _, ok := mg["allow"].(bool); !ok {
		t.Fatalf("macro_gate.allow 非 bool: %+v", mg)
	}
	if w, _ := mg["why"].(string); w == "" {
		t.Fatal("macro_gate.why 空")
	}
	// 当日事件清单须含夹具事件（noon UTC 恒当日）。
	today := false
	if evs, ok := m["macro_events_today"].([]any); ok {
		for _, e := range evs {
			if em, _ := e.(map[string]any); em != nil && em["title"] == "EVD Test FOMC" {
				today = true
			}
		}
	}
	if !today {
		t.Fatalf("macro_events_today 缺夹具事件: %+v", m["macro_events_today"])
	}
	if !strings.Contains(string(snap), "captured_at") {
		t.Fatal("captured_at 缺")
	}
}

// 读败降级锚：键无 eval/proposal 行=快照缺对应段不阻（归因面不阻律）。
func TestDecisionEvidenceSparse(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	r := &Runner{pool: pool}
	snap := r.decisionEvidence(ctx, OpenSpec{StrategyRef: 1, Venue: "okx",
		InstID: "NOSUCH-USD-SWAP", Direction: "short_perp", Template: "dir_perp_mom"}, "")
	if len(snap) == 0 {
		t.Fatal("稀疏面快照不应整体败")
	}
	var m map[string]any
	if err := json.Unmarshal(snap, &m); err != nil {
		t.Fatal(err)
	}
	if _, has := m["eval"]; has {
		t.Fatal("无 eval 行不得产 eval 段")
	}
	if _, has := m["proposal"]; has {
		t.Fatal("无 proposal 行不得产 proposal 段")
	}
}
