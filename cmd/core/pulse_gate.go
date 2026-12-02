// pulse_gate.go —— 评臂活性脉搏闸（工单O-54603）：md_eval_pulse
// enabled=t 模板超龄检测→ops_event 升件。病灶实证=17:15「集体死亡」
// 误报根因：指纹闸（#22904）下 last_eval_ts=版本史插入新鲜度合法
// 冻结 ~24h（1D 棒 roll 间判词未迁零 INSERT），臂全活而脉冲面读成
// 死——监控数据存在、活性判据撒谎。本闸判据两列分读：
//
//	last_scan_ts（md_eval_beat 桥——臂本拍在评估真信号，evalgate
//	  单点闸节流上报）鲜=活，不论 eval 冻多久；
//	last_scan_ts 缺席（未接脉搏面）回退 last_eval_ts 保守阈。
//
// 分级（spec 钦定）：enabled 超龄=warn（量表行载）、超龄×2=升件
// （escEdgeUV 指纹去重+复绿自闭）；candidate/disabled/未册模板
// 不报警（未启用静默合法）。扫表驱动=fin_opp_template state='enabled'
// ∧enabled EXISTS 判定——新族注册即入闸零码改，禁硬编码名单。
// 闸自身活性自证=gaugeDue 量表心跳（ticket='pulse_gate'）+expectDecls
// 断供登记（expect_* 升件兜底——闸死了谁知道的 watchdog 悖论由
// expectProdEscCheck 代管）。
package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	pulseScanStaleDef  = 12 * time.Hour // 扫描脉搏超龄 warn 阈缺省（拍距分钟-小时级×裕）
	pulseEvalStaleDef  = 36 * time.Hour // 未接脉搏面回退 eval 阈缺省（>1D棒roll合法冻结~25h）
	pulseGateBeatEvery = 6 * time.Hour  // 量表心跳拍距（gaugeDue 同纹抑）
	pulseGateTicket    = "pulse_gate"
	pulseGateClass     = "eval_pulse_stale"
)

// pulseStale 单模板判级载（base=warn 阈；over=age>base；dead=age>2×base）。
type pulseStale struct {
	template string
	signal   string // scan=扫描脉搏面 / eval=版本史面回退
	age      time.Duration
	base     time.Duration
	evalN24  int
}

func (s pulseStale) over() bool { return s.age > s.base }
func (s pulseStale) dead() bool { return s.age > 2*s.base }

// pulseStaleCfg 阈值热读（小时键→Duration；缺/坏=def——判据键归
// app_config 不硬编进码，调阈免重启）。
func (c coreService) pulseStaleCfg(key string, def time.Duration) time.Duration {
	if c.cfg == nil {
		return def
	}
	if v, err := c.cfg.GetFloat(key); err == nil && v > 0 {
		return time.Duration(v * float64(time.Hour))
	}
	return def
}

// pulseGateScan enabled 判定+脉冲行联查逐件判级（扫表驱动——template
// 名归一化对齐 '_'/'-' 方言：pulse 出 eval 写径 template、册出
// fin_opp_template.template，两侧历史各有连字符/下划线形）。
// 返 (enabled 模板判级全集, error)——复绿径须见全员（dead=false
// 调用是 recoverNote 唯一触发面，漏报=死窗永不自闭）。
func (c coreService) pulseGateScan(ctx context.Context) ([]pulseStale, error) {
	rows, err := c.pool.Query(ctx, `SELECT p.template, p.last_eval_ts, p.last_scan_ts,
		p.eval_n_24h,
		EXISTS(SELECT 1 FROM fin_opp_template t
			WHERE replace(t.template,'_','-')=replace(p.template,'_','-')
			AND t.state='enabled' AND t.enabled) AS en
		FROM md_eval_pulse p`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	scanStale := c.pulseStaleCfg("research.pulse.scan_stale_hours", pulseScanStaleDef)
	evalStale := c.pulseStaleCfg("research.pulse.eval_stale_hours", pulseEvalStaleDef)
	var out []pulseStale
	for rows.Next() {
		var template string
		var lastEval, lastScan *time.Time
		var evalN int
		var en bool
		if err := rows.Scan(&template, &lastEval, &lastScan, &evalN, &en); err != nil {
			return nil, err
		}
		if !en {
			continue // candidate/disabled/未册——未启用静默合法不报警
		}
		var s pulseStale
		s.template, s.evalN24 = template, evalN
		switch {
		case lastScan != nil:
			s.signal, s.age, s.base = "scan", time.Since(*lastScan), scanStale
		case lastEval != nil:
			s.signal, s.age, s.base = "eval", time.Since(*lastEval), evalStale
		default:
			continue // 双戳皆缺=脉冲行病态（NOT NULL 理论不可达）让位
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// pulseGateCheck escLoop 挂点（60s 拍）：enabled 模板逐件判级——
// age>2×阈=升件 eval_pulse_stale/eval:<template>（escEdgeUV 指纹
// 去重+复绿自闭），阈<age≤2×阈=warn 载量表名单；全员 dead=false
// 调用保 recoverNote 复绿径。末尾 gaugeDue 心跳行——指纹=超龄
// 名单集+enabled 分母（名单变=新现实即发，同纹 6h 拍一；
// expectDecls 断供登记兜底闸死）。
func (c coreService) pulseGateCheck(ctx context.Context, deadSince map[string]time.Time) {
	verdicts, err := c.pulseGateScan(ctx)
	if err != nil {
		return // 读件败本拍让位（全谱同律）
	}
	var flagged []string
	for _, v := range verdicts {
		v := v
		if v.over() {
			flagged = append(flagged, v.template)
		}
		c.escEdgeUV(ctx, deadSince, pulseGateClass, "eval:"+v.template, "@", v.dead(), func() string {
			return fmt.Sprintf("评臂活性/%s: template=%s %s面超龄 %s（warn阈 %s，eval_n_24h=%d）——评估臂疑死/断供，活性判据=%s_ts；复绿自闭，定性归唤知会话",
				v.signal, v.template, v.signal, v.age.Round(time.Minute), v.base, v.evalN24, v.signal)
		})
	}
	sort.Strings(flagged)
	fps := append([]string{fmt.Sprintf("en=%d", len(verdicts))}, flagged...)
	fp := fpHash(fps)
	var b strings.Builder
	fmt.Fprintf(&b, "v=%s 评臂脉搏闸 enabled=%d 超龄=%d", fp, len(verdicts), len(flagged))
	if len(flagged) > 0 {
		b.WriteString(" | " + strings.Join(flagged, ","))
	}
	if gaugeDue(ctx, c, pulseGateTicket, fp, pulseGateBeatEvery) {
		if _, err := c.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表',$1,$2)`,
			pulseGateTicket, b.String()); err != nil {
			// 写败静默让位——expectDecls 断供面兜底（闸死了谁知道）
		}
	}
}
