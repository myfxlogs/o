// depcount.go —— depblind 对窗内行数对账件（depblind.go 行数棘轮拆分径
// O-46378：depPair 族→产者/消费者窗内行数 SQL 映射独立成件，判据语义零动）。
package hunger

import (
	"context"
	"fmt"
)

// depCounts 对窗内行数（信号对=md_signal kind×fin_opp_eval template 7d
// 同款口径；腿对=md_ticks inst 10min 新鲜行×消费者在册恒 1——腿对消费者
// =activeSet 枚举本体，在册即需求）。缺席消费者对 consN 恒 -1。
func (s *Sensor) depCounts(ctx context.Context, p depPair) (prodN, consN int, err error) {
	switch p.family {
	case "signal":
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM md_signal
			WHERE kind=$1 AND ts>now()-make_interval(days=>$2)`,
			p.producer, depblindSignalDays).Scan(&prodN); err != nil {
			return 0, 0, fmt.Errorf("产者信号行数读败: %w", err)
		}
		if p.consumerAbsent {
			return prodN, -1, nil
		}
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
			WHERE template=$1 AND ts>now()-make_interval(days=>$2)`,
			p.consumer, depblindSignalDays).Scan(&consN); err != nil {
			return 0, 0, fmt.Errorf("消费者评估行数读败: %w", err)
		}
	case "leg":
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM md_ticks
			WHERE inst_id=$1 AND venue<>'sim' AND ts>now()-make_interval(mins=>$2)`,
			p.producer, depblindLegFreshMin).Scan(&prodN); err != nil {
			return 0, 0, fmt.Errorf("产者行情行数读败: %w", err)
		}
		consN = 1 // 消费者在册恒真（枚举本体=需求方）
	case "scan": // T-0401③粗扫活性——产者=md_tick_scan recv_ts 新鲜行数
		// （O-49710：度量对齐消费容忍——recv_ts 本机收讫戳+60min 窗同
		// quotes_face scanFreshSQL；ts=venue 行情戳让位环静默虚火根修）
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM md_tick_scan
			WHERE recv_ts>now()-make_interval(mins=>$1)`,
			depblindScanRecvFreshMin).Scan(&prodN); err != nil {
			return 0, 0, fmt.Errorf("产者粗扫行数读败: %w", err)
		}
		consN = 1
	case "subreq": // T-0401③晋级滞留——产者=超龄 open 请求在册，消费者=同键新鲜 tick
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_sub_request
			WHERE inst_id=$1 AND state='open' AND ts<now()-make_interval(mins=>$2)`,
			p.producer, depblindLegFreshMin).Scan(&prodN); err != nil {
			return 0, 0, fmt.Errorf("产者晋级请求读败: %w", err)
		}
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM md_ticks
			WHERE inst_id=$1 AND venue<>'sim' AND ts>now()-make_interval(mins=>$2)`,
			p.consumer, depblindLegFreshMin).Scan(&consN); err != nil {
			return 0, 0, fmt.Errorf("消费者晋级 tick 读败: %w", err)
		}
	case "table":
		if err = s.pool.QueryRow(ctx, p.prodSQL, depblindTableDays).Scan(&prodN); err != nil {
			return 0, 0, fmt.Errorf("产者表行数读败: %w", err)
		}
		if err = s.pool.QueryRow(ctx, p.consSQL, depblindTableDays).Scan(&consN); err != nil {
			return 0, 0, fmt.Errorf("消费者表行数读败: %w", err)
		}
	case "config":
		if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM app_config
			WHERE split_part(key,'.',1)=$1`,
			p.producer).Scan(&prodN); err != nil {
			return 0, 0, fmt.Errorf("配置键域行数读败: %w", err)
		}
		if p.consumerAbsent {
			return prodN, -1, nil
		}
		consN = 1 // 册载读者在册恒真（读面册=需求方登记）
	default:
		return 0, 0, fmt.Errorf("未知依赖对族: %s", p.family)
	}
	return prodN, consN, nil
}
