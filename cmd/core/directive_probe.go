package main

// directive_probe.go —— O-70310 业主指令→机械闸对拍探（spec②：
// 指令账与闸态背离=升件信号）。机嫁段在 directive_gate.go——
// 本件只读两账对拍不动闸。

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/escpost"
)

// directiveProbe 对拍探：verify 窗内指令史按 id 序折叠期望闸态
// （收紧→tightenV，确认放松→relaxV，裸放松不动=维持前值）vs 实际
// 闸值——背离=升件信号。裸放松期望=维持现状（收紧中）故不报——
// 「待确认」已由机嫁段 Observe 行在案。
func directiveProbe(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client) error {
	lookH, err := cfg.GetFloat("directive.gate.verify_lookback_h")
	if err != nil || lookH <= 0 {
		lookH = 720
	}
	rows, err := directiveRows(ctx, pool,
		` AND ts > now() - ($2 || ' hours')::interval`,
		strconv.FormatFloat(lookH, 'f', -1, 64))
	if err != nil {
		return fmt.Errorf("directive probe scan: %w", err)
	}
	for _, r := range directiveRules {
		expected := "" // ""=窗内无指令史——期望=现状不判
		for _, row := range rows {
			switch r.eval(row.Note) {
			case actTighten:
				expected = r.tightenV
			case actConfirmRelax:
				expected = r.relaxV
			}
		}
		if expected == "" {
			continue
		}
		want, _ := strconv.ParseBool(expected)
		got, gerr := directiveGateValue(ctx, pool, r.key)
		if gerr != nil {
			log.Printf("[directive-gate] 闸值读败 key=%s: %v（按未收紧面判）", r.key, gerr)
		}
		if got != want {
			note := fmt.Sprintf("指令账与闸态背离：%s 期望=%s 实际=%v（窗内指令史折叠判）——指令在账闸未动=信号（人工翻回亦显形）",
				r.key, expected, got)
			if _, err := escpost.Insert(ctx, pool, directiveEscClass, r.key, note, directiveDedup); err != nil {
				log.Printf("[directive-gate] 对拍信号落败 key=%s: %v", r.key, err)
			} else {
				log.Printf("[directive-gate] 对拍背离 %s 期望=%s 实际=%v", r.key, expected, got)
			}
		}
	}
	return nil
}

// directiveGateValue 闸值直读（app_config 库面真值——cfg 快照 LISTEN
// 重载有毫秒级滞后，对拍探须读落账真态否则机嫁当拍即假背离）。
// 键缺/非布尔形=未收紧面 false（fail-open 读径同 hedge 消费侧先例）。
func directiveGateValue(ctx context.Context, pool *pgxpool.Pool, key string) (bool, error) {
	var raw []byte
	err := pool.QueryRow(ctx, `SELECT value FROM app_config WHERE key=$1`, key).Scan(&raw)
	if err != nil {
		return false, err
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s == "true", nil
	}
	return false, fmt.Errorf("%s: 非布尔形", key)
}
