package posreason

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// O-70530 词表锚：CloseCode 归一面——dir_* 方向族实现细节折叠进业务判据码
// （同族同码聚类键），未映射原词直通零迁移可见，margin 序事由独立词表。
func TestCloseCodeNorm(t *testing.T) {
	cases := map[string]string{
		"dir_stop_loss":        "stop_loss",
		"dir_take_profit":      "take_profit",
		"dir_signal_flip":      "signal_flip",
		"dir_ttl":              "ttl_guard",
		"max_hold":             "ttl_guard",
		"funding_flip":         "funding_flip",
		"funding_flip_preempt": "funding_flip",
		"dd_30d":               "breaker",
		"dir_loss_breaker":     "breaker",
		"strategy_degraded":    "strategy_degraded",
		"emergency_exit":       "emergency_exit",
		"unknown_future_kind":  "unknown_future_kind",
		"":                     "",
	}
	for in, want := range cases {
		if got := CloseCode(in); got != want {
			t.Fatalf("CloseCode(%q)=%q want %q", in, got, want)
		}
	}
}

func TestMarginCode(t *testing.T) {
	cases := map[string]string{
		"strategy_dead":  "strategy_dead",
		"ratio_kill:1.2": "ratio_kill",
		"ratio_kill":     "ratio_kill",
		"flatten_retry":  "margin_repay",
		"manual_flatten": "margin_close",
		"":               "margin_close",
	}
	for in, want := range cases {
		if got := MarginCode(in); got != want {
			t.Fatalf("MarginCode(%q)=%q want %q", in, got, want)
		}
	}
}

func TestCloseKVShape(t *testing.T) {
	kv := CloseKV("stop_loss", "dir_stop_loss", "SL -2.1%", map[string]any{
		"trigger_px": 98.5, "pnl_bps": -210.0}, 42, 777, "guard")
	c, ok := kv["close"].(map[string]any)
	if !ok {
		t.Fatal("CloseKV 顶层须 {\"close\":{...}} 单壳")
	}
	if c["code"] != "stop_loss" || c["trigger_kind"] != "dir_stop_loss" ||
		c["decision_id"] != int64(42) || c["close_exec_id"] != int64(777) ||
		c["actor"] != "guard" || c["trigger_px"] != 98.5 {
		t.Fatalf("CloseKV 载荷字段缺/错: %+v", c)
	}
}

// fakeRow pgx.Row 桩——OpenAttribution 读缝离线验证（模板码+kv 判据件）。
type fakeRow struct {
	vals []any
	err  error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.vals) {
		return errors.New("scan arity")
	}
	for i, v := range r.vals {
		switch d := dest[i].(type) {
		case *string:
			if s, ok := v.(string); ok {
				*d = s
			}
		case **int64:
			if n, ok := v.(*int64); ok {
				*d = n
			} else {
				*d = nil
			}
		}
	}
	return nil
}

type fakeQuerier struct{ row pgx.Row }

func (q fakeQuerier) QueryRow(context.Context, string, ...any) pgx.Row {
	return q.row
}

func TestOpenAttributionTemplateCode(t *testing.T) {
	prop, hyp := int64(9), int64(11)
	q := fakeQuerier{row: fakeRow{vals: []any{
		"basis_fade", "long", "OKX", &prop, &hyp}}}
	code, kv, err := OpenAttribution(context.Background(), q, 7, 42,
		map[string]any{"signal_src": "signal_bus"})
	if err != nil {
		t.Fatal(err)
	}
	if code != "basis_fade" {
		t.Fatalf("code=%q want template_ref 原词", code)
	}
	op, ok := kv["open"].(map[string]any)
	if !ok {
		t.Fatal("kv 顶层须 {\"open\":{...}} 单壳")
	}
	if op["template"] != "basis_fade" || op["direction"] != "long" ||
		op["venue"] != "OKX" || op["proposal_ref"] != int64(9) ||
		op["hypothesis_ref"] != int64(11) || op["decision_id"] != int64(42) ||
		op["signal_src"] != "signal_bus" {
		t.Fatalf("open 判据件缺/错: %+v", op)
	}
}

func TestOpenAttributionDegrades(t *testing.T) {
	// 读败=unattributed+err 上抛（调用面降级记忆不阻钱径）——strategy 缺席
	// 分支由 strategyRef<=0 覆盖；读败分支走 fakeRow.err。
	code, kv, err := OpenAttribution(context.Background(),
		fakeQuerier{row: fakeRow{err: errors.New("conn reset")}}, 7, 0, nil)
	if err == nil || code != "unattributed" {
		t.Fatalf("读败须 unattributed+err 上抛, got code=%q err=%v", code, err)
	}
	op, _ := kv["open"].(map[string]any)
	if _, has := op["strategy_lookup_err"]; !has {
		t.Fatal("读败须留 strategy_lookup_err 痕")
	}

	code, kv, err = OpenAttribution(context.Background(),
		fakeQuerier{row: fakeRow{}}, 0, 0, nil)
	if err != nil || code != "unattributed" {
		t.Fatalf("strategyRef=0 须 unattributed 零查询, got code=%q err=%v", code, err)
	}
	if _, ok := kv["open"].(map[string]any); !ok {
		t.Fatal("kv 顶层须 open 壳")
	}
}

// O-99830 决策时点证据快照并入锚：空/坏 JSON 不并入不阻；合法快照落
// reason_kv.decision_evidence 兄弟键（open 壳不动）。
func TestWithDecisionEvidence(t *testing.T) {
	akv := map[string]any{"open": map[string]any{"code": "dir_perp_mom"}}
	// 空快照=旧径零变化。
	WithDecisionEvidence(akv, nil)
	WithDecisionEvidence(akv, []byte(""))
	if _, has := akv["decision_evidence"]; has {
		t.Fatal("空快照不得产 decision_evidence 键")
	}
	// 坏 JSON 不并入不阻。
	WithDecisionEvidence(akv, []byte("{bad"))
	if _, has := akv["decision_evidence"]; has {
		t.Fatal("坏 JSON 快照不得并入")
	}
	// 合法快照并入兄弟键。
	snap := []byte(`{"eval":{"verdict":"proposed"},"proposal":{"state":"fin_armed"}}`)
	WithDecisionEvidence(akv, snap)
	de, ok := akv["decision_evidence"].(map[string]any)
	if !ok {
		t.Fatalf("decision_evidence 须 map 形: %T", akv["decision_evidence"])
	}
	if de["proposal"].(map[string]any)["state"] != "fin_armed" {
		t.Fatalf("快照内容丢失: %+v", de)
	}
	if akv["open"].(map[string]any)["code"] != "dir_perp_mom" {
		t.Fatal("open 壳被快照并入改写")
	}
}
