// perfnav_strike_gate.go —— O-100022 official strike 前置闸：
// O-100003③ sweep币负残 artifact（DOGE/ETH/FIL+USDT键）闭合态
// 机读化——未闭合=official 自动挂起（不写 strike 行）+升件，
// shadow 照跑；闭合=窗内下一重试拍自动放行（禁「记得挂」人肉断尾）。
//
// 双证据判据（CTO 2026-12-11 查账径钦定）：
//
//	①机读面——fin_recon_component 在窗内无 artifact 币种告警行
//	  （该表只在 recon 判 over 时落行=行在=差未出阈；调零径
//	  recon_adjust/豁免径 fin_known_residual 均归此面——豁免
//	  吸收后 over=false 行即停）；
//	②签键面——ops_event seat=COS note 含 cos_final 标记行在
//	  窗内（逐币判词/豁免文档化的签字凭据——O-100003③「调零
//	  或豁免文档化」之文档化半件）。
//
// closed=①∧②——缺一即挂。读败=fail-closed 按未闭合处置。
package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/escpost"
)

// artifactGateCCYs ②负残 artifact 币集——O-100003③点名三币
// （DOGE-295.4/ETH-0.0026/FIL-1.21 账本负残）+USDT键。
// app_config 'perfnav.strike_gate.ccys' 逗号分隔可覆写（缺省
// 用本集——键缺席/空=回退缺省不放开闸面）。
var artifactGateCCYs = []string{"DOGE", "ETH", "FIL", "USDT"}

const (
	// artifactGateRowWindow 告警行活性窗——recon 对 over 键每拍
	// (~15s) 落行；30min 静默=该键已出阈（调零/豁免后行止）。
	// 偏保守向：窗内残行=按未闭合计（迟到放行不误放行）。
	artifactGateRowWindow = 30 * time.Minute
	// artifactGateCosFinalWindow 签键行有效窗——cos_final 判词
	// 对键集语义有期，7d 滚动逼定期再证（artifact 集变化后旧
	// 签不覆盖新债）。
	artifactGateCosFinalWindow = 7 * 24 * time.Hour
	// artifactGateEscDedup 挂起升件去重窗——窗内 90min official
	// 重试节拍 15min×N，6h 一升件防刷屏又不失提醒。
	artifactGateEscDedup = 6 * time.Hour
)

// artifactGateState 闸判结果——openKeys=窗内仍在告警的
// venue|account|ccy 键列（空=机读面清）；cosFinal=签键面在案。
type artifactGateState struct {
	openKeys []string
	cosFinal bool
	closed   bool
	err      error
}

// perfnavArtifactGateCheck 双证据判读——读败 err 上抛由调用侧
// fail-closed 按未闭合处置（证据不可得=不得放行 official）。
func (c coreService) perfnavArtifactGateCheck(ctx context.Context) artifactGateState {
	var st artifactGateState
	ccys := artifactGateCCYList(ctx, c.pool)

	// ①机读面：artifact 币种窗内告警行（行在=over 未出阈）。
	rows, err := c.pool.Query(ctx, `
		SELECT account_id||'|'||venue||'|'||ccy
		FROM fin_recon_component
		WHERE ccy = ANY($1) AND ts > now() - $2::interval
		GROUP BY account_id,venue,ccy`, ccys, artifactGateRowWindow.String())
	if err != nil {
		st.err = fmt.Errorf("recon_component 读败: %w", err)
		return st
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			st.err = fmt.Errorf("recon_component scan 败: %w", err)
			return st
		}
		st.openKeys = append(st.openKeys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		st.err = fmt.Errorf("recon_component 行集败: %w", err)
		return st
	}

	// ②签键面：COS cos_final 行窗内在案。
	if err := c.pool.QueryRow(ctx, `
		SELECT count(*) > 0 FROM ops_event
		WHERE seat='COS' AND note LIKE '%cos_final%'
		  AND ts > now() - $1::interval`,
		artifactGateCosFinalWindow.String()).Scan(&st.cosFinal); err != nil {
		st.err = fmt.Errorf("cos_final 签键读败: %w", err)
		return st
	}

	st.closed = len(st.openKeys) == 0 && st.cosFinal
	return st
}

// artifactGateCCYList 币集解析——app_config 'perfnav.strike_gate.ccys'
// 逗号分隔覆写优先（去空白去空项、统一大写）；键缺席/读败/空集
// 回退缺省 DOGE,ETH,FIL,USDT——fail-closed 不放开闸面（空集放行
// 等于拆闸）。
func artifactGateCCYList(ctx context.Context, pool *pgxpool.Pool) []string {
	var raw string
	if err := pool.QueryRow(ctx,
		`SELECT value#>>'{}' FROM app_config WHERE key='perfnav.strike_gate.ccys'`).
		Scan(&raw); err != nil {
		return artifactGateCCYs
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.ToUpper(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return artifactGateCCYs
	}
	return out
}

// perfnavArtifactGateEsc 挂起升件——escpost.Insert 统一径
// （票抑/去重/经济闸/分诊路由全继承）；scope 带 nav_date 使逐日
// 挂起各自成件，note 载缺项明细指引闭合动作。
func (c coreService) perfnavArtifactGateEsc(ctx context.Context,
	navDate time.Time, st artifactGateState) {
	nd := navDate.Format("2006-01-02")
	var why []string
	if len(st.openKeys) > 0 {
		why = append(why, fmt.Sprintf("recon告警键未清=%d [%s]",
			len(st.openKeys), strings.Join(st.openKeys, ",")))
	}
	if !st.cosFinal {
		why = append(why, "cos_final签键缺")
	}
	if st.err != nil {
		why = append(why, "闸读败="+st.err.Error())
	}
	note := fmt.Sprintf("official strike前置闸挂起 nav=%s——②负残闭合未达:%s。闭合后窗内重试拍自动放行；机读面=recon告警键清零,签键面=ops_event seat=COS note含cos_final", nd, strings.Join(why, ";"))
	if _, err := escpost.Insert(ctx, c.pool, "perfnav_gate",
		"strike_precond:"+nd, note, artifactGateEscDedup); err != nil {
		log.Printf("WARN: perfnav 闸挂起升件写败 nav=%s: %v", nd, err)
	}
}
