// Package risk —— 风控单入口（全系统唯一交易前闸 G6）。
// Check(Intent)=唯一 pre-trade 闸：fail-closed、每判留痕 fin_risk_decision、
// deny 按 reason 闭集计数、allow 产单次时效放行令牌。红线：risk 不 import
// invest/research/execution 域包——判据只读 config+DB 事实行。
package risk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/legset"
	"o/internal/platform/rejects"
)

// Intent 执行意图（完整性校验缺字段=deny）。Kind 空值=open（兼容既有 caller）；
// close=平仓径——kill_switch/各上限不拦（敞口只减不增，拦平仓=存风险），留痕照落。
type Intent struct {
	StrategyRef int64    `json:"strategy_ref"`
	Venue       string   `json:"venue"`
	InstID      string   `json:"inst_id"`
	Legs        []string `json:"legs"`
	NotionalUSD float64  `json:"notional_usd"`
	Leverage    float64  `json:"leverage"`
	Kind        string   `json:"kind"`
}

// kindOrOpen kind 归一（空=open）——留痕写面统一口径。
func (in Intent) kindOrOpen() string {
	if in.Kind == "" {
		return "open"
	}
	return in.Kind
}

// Decision 判定出件（allow 附令牌——执行件只认令牌）。
type Decision struct {
	Allow      bool
	Reason     string
	DecisionID int64
	TokenID    string
	Expires    time.Time
}

// Gate 风控闸（判据全 risk.* 热启读，缺任一键=deny missing_param）。
type Gate struct {
	pool *pgxpool.Pool
	cfg  *config.Client
	rej  *rejects.Door
	// equity venue 净权益现读件（T-0048：快照行出局——决策时点 balances/AccountSummary
	// 实读注入；nil=concentration 判件缺席 fail-closed 拒开）。
	equity func(ctx context.Context, venue string) (float64, error)
}

// WithEquity 挂 venue 权益现读件（cmd 装配层接线——risk 域不识 venue 方言）。
func (g *Gate) WithEquity(fn func(ctx context.Context, venue string) (float64, error)) *Gate {
	g.equity = fn
	return g
}

func NewGate(pool *pgxpool.Pool, cfg *config.Client) *Gate {
	return &Gate{pool: pool, cfg: cfg,
		rej: rejects.New("risk", "kill_switch", "missing_param", "intent_incomplete", "equity_missing",
			"notional_cap", "venue_concentration", "exposure_cap", "death_gradient",
			"token_missing", "token_expired", "token_used", "intent_mismatch", "write_err",
			"guard_suspended", "suspend_read_err", "dir_budget_exhausted", "dir_notional_cap", "dir_trade_loss_cap")}
}

func (g *Gate) getF(k string) (float64, error) { return g.cfg.GetFloat(k) }
func (g *Gate) getB(k string) (bool, error)    { return g.cfg.GetBool(k) }

// Check 唯一交易前闸。判序：kill switch（最高优先，close 径不适用）→intent 完整性
// →ttl 读备（close 径唯一判据键）→open 径：判据读备（缺键=deny）→名义上限
// →venue 集中度→总敞口→allow+令牌。in 本体不改动——intent blob 序列化须与
// 执行件 ConsumeToken 侧逐字节一致（令牌 intent_hash 契约），kind 只进留痕列。
func (g *Gate) Check(ctx context.Context, in Intent) Decision {
	kind := in.kindOrOpen()
	// kill switch（close 径跳过——敞口只减不增，拦平仓=存风险；留痕 deny 照落 open 径）。
	if kind != "close" {
		kill, err := g.getB("risk.kill_switch")
		if err == nil && kill {
			return g.deny(ctx, in, "kill_switch")
		}
	}
	if in.StrategyRef == 0 || in.Venue == "" || in.InstID == "" || len(in.Legs) == 0 || in.NotionalUSD <= 0 {
		return g.deny(ctx, in, "intent_incomplete")
	}
	// T-0423 守卫熔断挂起（open 径专属判据——close 径不查：敞口只减不增，
	// 平仓权保留=只出不进）。挂起面读败=fail-closed 拒开（不知挂否=不裸放）。
	if kind != "close" {
		var susp int
		if err := g.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
			WHERE strategy_ref=$1 AND lifted_at IS NULL`, in.StrategyRef).Scan(&susp); err != nil {
			return g.deny(ctx, in, "suspend_read_err")
		}
		if susp > 0 {
			return g.deny(ctx, in, "guard_suspended")
		}
	}
	ttl, errTTL := g.getF("risk.token_ttl_seconds")
	if errTTL != nil {
		return g.deny(ctx, in, "missing_param")
	}
	if kind != "close" {
		maxN, err1 := g.getF("risk.max_notional_usd")
		maxPct, err2 := g.getF("risk.max_venue_pct")
		maxExp, err3 := g.getF("risk.max_exposure_usd")
		if err1 != nil || err2 != nil || err3 != nil {
			return g.deny(ctx, in, "missing_param")
		}
		if in.NotionalUSD > maxN {
			return g.deny(ctx, in, "notional_cap")
		}
		// venue 集中度：该 venue 现有 open 敞口+本意图 > equity*max_pct。
		// 权益=venue 现读（快照出局——读败=fail-closed 拒开，禁陈拍裁决）。
		var eq, vExp, tExp float64
		if g.equity == nil {
			return g.deny(ctx, in, "missing_param")
		}
		eqV, err := g.equity(ctx, in.Venue)
		if err != nil {
			return g.deny(ctx, in, "equity_missing")
		}
		eq = eqV
		// T-0136 口径修：venue 分子=open 持仓名义+在途 intent（已发令牌未
		// 成交执行行）——armed 策略开火时竞额度非注册时占死（额度本义=真实
		// 敞口上限非管道上限；armed 未开仓 3.5k 占死额度死锁实证）。
		// 升件#9802①：exec state='open' 持仓期恒 open（markClosed 才迁）——
		// 在持分态须以「无 fin_position 挂行」谓词互斥，否则同仓 position+exec
		// 双计敞口，venue 集中度/总敞口实阈打半折误拒。
		// 升件#52171：钻件仓瞬态顶占额度——集中度分子只计产线仓(legset.ProdStratSQL 单源滤)。
		_ = g.pool.QueryRow(ctx,
			`SELECT COALESCE(sum(p.notional_usd),0) FROM fin_position p
			WHERE p.state<>'closed' AND EXISTS(
			  SELECT 1 FROM fin_strategy s WHERE s.id=p.strategy_ref AND s.venue=$1 `+legset.ProdStratSQL("s")+`)`,
			in.Venue).Scan(&vExp)
		var inflight float64
		_ = g.pool.QueryRow(ctx,
			`SELECT COALESCE(sum(e.notional_usd),0) FROM fin_execution e
			WHERE e.state='open' AND NOT EXISTS(
			  SELECT 1 FROM fin_position p WHERE p.execution_id=e.id) AND EXISTS(
			  SELECT 1 FROM fin_strategy s WHERE s.id=e.strategy_ref AND s.venue=$1 `+legset.ProdStratSQL("s")+`)`,
			in.Venue).Scan(&inflight)
		vExp += inflight
		_ = g.pool.QueryRow(ctx,
			`SELECT COALESCE(sum(x),0) FROM (
			  SELECT sum(p.notional_usd) x FROM fin_position p JOIN fin_strategy s ON s.id=p.strategy_ref
			    WHERE p.state<>'closed' `+legset.ProdStratSQL("s")+`
			  UNION ALL SELECT sum(e.notional_usd) FROM fin_execution e JOIN fin_strategy s ON s.id=e.strategy_ref
			    WHERE e.state='open' `+legset.ProdStratSQL("s")+` AND NOT EXISTS(
			    SELECT 1 FROM fin_position p WHERE p.execution_id=e.id)) t`).Scan(&tExp)
		if eq > 0 && (vExp+in.NotionalUSD) > eq*maxPct {
			return g.deny(ctx, in, "venue_concentration")
		}
		// T-0355 读面根修：产品仓（dcd_baseline 凭据族）计入总敞口——取数走
		// 统一持仓读面 fin_position_view kind='dcd' 同径，币量→USD 估值同
		// cockpit 径。闸面 fail-closed：估不出敞口（视图读败/无 tick/非正价）
		// =拒放——不取显示面「无 tick=0 不虚计」口径（闸面保守取钉票语义）。
		// T-0364：kind='dcd'=策略域——业主域凭据视图分流 kind='dcd_owner'
		// 天然不入敞口分子（业主独立仓 venue 托管不变）。exec 仓原径零动。
		dcdUSD, ok := g.dcdExposureUSD(ctx)
		if !ok {
			return g.deny(ctx, in, "exposure_cap")
		}
		tExp += dcdUSD
		// 死刑梯度（业主令 2026-11-15「死刑真实性归医生裁」件——death_grad.go
		// beat 按三窗年化 DMSet 自调）：lifecycle.death_factor 乘总敞口阈=
		// 能力收缩只减不增（open 径专属,close 径不查同 kill_switch 契——
		// 敞口只减不增）。缺行/读败/越域值=1.0：梯度=附加约束层,底层
		// risk.max_* 基线恒守——因子层坏不死锁活路。fac<1 拒因记
		// death_gradient（拒遥测分病饿与基线满两态,自观账可读）。
		fac := 1.0
		if f, ferr := g.getF("lifecycle.death_factor"); ferr == nil && f > 0 && f < 1 {
			fac = f
		}
		if (tExp + in.NotionalUSD) > maxExp*fac {
			if fac < 1 {
				return g.deny(ctx, in, "death_gradient")
			}
			return g.deny(ctx, in, "exposure_cap")
		}
		if d := g.dirBookDeny(ctx, in); d != nil {
			return *d // 方向书子预算闸（棒3——dir_gate.go 件）
		}
	}
	return g.allow(ctx, in, int64(ttl))
}

// dcdExposureUSD 产品仓敞口 USD 估值（T-0355）：fin_position_view kind='dcd'
// （策略域——T-0364 业主域凭据分流 kind='dcd_owner' 不入分子）行逐行
// Σamt×价——USDT/USD 名义直入，余币按 ccy-USDT 最新 tick 折算
// （md_ticks/md_mark_index 双源 UNION 取最新，同 cockpit_face 径）。
// ok=false=任一不可估（视图读败/扫描败/无 tick 行/NULL 或非正价），
// 调用方按 fail-closed 拒放——闸面不许「估不出按零计」。
func (g *Gate) dcdExposureUSD(ctx context.Context) (float64, bool) {
	rows, err := g.pool.Query(ctx,
		`SELECT ccy,notional FROM fin_position_view WHERE kind='dcd'`)
	if err != nil {
		return 0, false
	}
	defer rows.Close()
	var usd float64
	for rows.Next() {
		var ccy string
		var amt float64
		if err := rows.Scan(&ccy, &amt); err != nil {
			return 0, false
		}
		px := 1.0
		if ccy != "USDT" && ccy != "USD" {
			var p *float64
			err := g.pool.QueryRow(ctx, `SELECT p FROM (
			      SELECT ts,last AS p FROM md_ticks WHERE inst_id=$1||'-USDT' AND venue<>'sim'
			      UNION ALL
			      SELECT ts,px AS p FROM md_mark_index WHERE inst_id=$1||'-USDT'
			    ) u ORDER BY ts DESC LIMIT 1`, ccy).Scan(&p)
			if err != nil || p == nil || *p <= 0 {
				return 0, false
			}
			px = *p
		}
		usd += amt * px
	}
	if err := rows.Err(); err != nil {
		return 0, false
	}
	return usd, true
}

// deny 留痕+计数+返回（fail-closed 统一径）。
func (g *Gate) deny(ctx context.Context, in Intent, reason string) Decision {
	g.rej.Inc(reason)
	blob, _ := json.Marshal(in)
	var id int64
	if err := g.pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'deny',$2,$3,$4) RETURNING id`, blob, reason, g.cfg.Generation(), in.kindOrOpen()).Scan(&id); err != nil {
		g.rej.Inc("write_err")
	}
	return Decision{Reason: reason, DecisionID: id}
}

// allow 留痕+产放行令牌（单次+时效——机械防绕过）。
func (g *Gate) allow(ctx context.Context, in Intent, ttl int64) Decision {
	blob, _ := json.Marshal(in)
	var id int64
	var exp time.Time
	if err := g.pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind,expires_at)
		VALUES($1,'allow','allow',$2,$3,now()+($4||' seconds')::interval) RETURNING id,expires_at`,
		blob, g.cfg.Generation(), in.kindOrOpen(), strconv.FormatInt(ttl, 10)).Scan(&id, &exp); err != nil {
		g.rej.Inc("write_err")
		return Decision{Reason: "write_err"}
	}
	sum := sha256.Sum256(blob)
	var tokID string
	if err := g.pool.QueryRow(ctx, `INSERT INTO fin_risk_token(decision_id,intent_hash,expires_at)
		VALUES($1,$2,$3) RETURNING token_id`, id, hex.EncodeToString(sum[:]), exp).Scan(&tokID); err != nil {
		g.rej.Inc("write_err")
		return Decision{Reason: "write_err"}
	}
	return Decision{Allow: true, Reason: "allow", DecisionID: id, TokenID: tokID, Expires: exp}
}

// ConsumeToken G7 执行件消费闸：令牌存在+未过期+未使用+intent 匹配→置 used_at 返 ok。
// 无令牌/过期/已用=deny（机械防绕过——非约定防）。
func (g *Gate) ConsumeToken(ctx context.Context, tokenID string, in Intent) Decision {
	blob, _ := json.Marshal(in)
	sum := sha256.Sum256(blob)
	var used *time.Time
	var exp time.Time
	var hash string
	err := g.pool.QueryRow(ctx,
		"SELECT used_at,expires_at,intent_hash FROM fin_risk_token WHERE token_id=$1", tokenID).Scan(&used, &exp, &hash)
	if err != nil {
		return g.deny(ctx, in, "token_missing")
	}
	if used != nil {
		return g.deny(ctx, in, "token_used")
	}
	if time.Now().After(exp) {
		return g.deny(ctx, in, "token_expired")
	}
	if hash != hex.EncodeToString(sum[:]) {
		return g.deny(ctx, in, "intent_mismatch") // 升件#9802②：异意图≠缺件——专属拒因分诊
	}
	if _, err := g.pool.Exec(ctx,
		"UPDATE fin_risk_token SET used_at=now() WHERE token_id=$1 AND used_at IS NULL", tokenID); err != nil {
		return g.deny(ctx, in, "token_missing")
	}
	return Decision{Allow: true, Reason: "allow", TokenID: tokenID}
}

// Rejects 观测面。
func (g *Gate) Rejects() map[string]int64 { return g.rej.Snapshot() }
