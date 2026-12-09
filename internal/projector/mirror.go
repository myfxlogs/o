// mirror.go —— 八桥表投影 SQL 面（T-0168/D-0030 §三谓词+§六 per-table 键）。
// 全部 upsert 语义按 D-0018 同键最新赢：ts 判表 WHERE EXCLUDED.ts>本表.ts；
// md_funding 同 ts=同值 DO NOTHING；md_macro_event 无 ts 全列覆写；
// fin_proposal 前向禁写 state 列组（回环禁——SG ev_proposal_sg 按 UPDATE OF
// state 触发，不写不触发）。numeric 以文本搬运保精度（零 float 折损）。
package projector

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// md 查询面（正本侧）——watermark 后的谓词切片。

const qTicks = `SELECT ts,venue,inst_id,last,bid,ask,vol_24h,recv_ts FROM md_ticks
	WHERE ts>$1 AND inst_id=ANY($2) ORDER BY ts`

const qMarkIdx = `SELECT ts,venue,inst_id,channel,px,recv_ts FROM md_mark_index
	WHERE ts>$1 AND inst_id=ANY($2) ORDER BY ts`

const qFunding = `SELECT ts,venue,inst_id,funding_rate,next_funding_rate,next_funding_ts,recv_ts FROM md_funding
	WHERE recv_ts>$1 AND inst_id=ANY($2) ORDER BY recv_ts`

// T-0272：信号道撤 ts 水印+kind 谓词——回戳形态行（stamped ts<wm，血统 lag
// 可达 8h）在水印径结构性失明；md_signal=(kind,key) latest-value 小表全量
// 镜像（serve/dualwrite 同形零占位参——set=nil 走 queryTs 零参径）。
const qSignal = `SELECT kind,key,val,meta,ts FROM md_signal ORDER BY ts`

// O-60920：消费臂扩——btcdisp 挖矿BTC比价面消费 md_dcd_product 全集
// BTC-USD C 向在架产品（非策略域）——谓词只投活策略 product_id 时
// 全策略退役=镜像结构性断流（SG 冻结 11-10 实证，谓词窄于消费同
// KB mirror-predicate-narrower-than-consumer 判例）。臂=消费谓词
// 原样（venue/direction/uly 前缀），过期产品 ts 不再推进自然退出
// 增量流，SG 存量行 expiry>now() 消费面自筛。
// O-70570：P 向臂补——earn tier2 候选面=okx P×notionalCcy=USDT
// （tier_pick.go lockCcy==w.ccy 同域单源）；缺臂时 venue 健在架
// （currency-pair P 对 218/products 211 实证）而 SG P 向结构性
// 冻结 10-30→tier2 永「no_product」白流实证。同判例第二次复发：
// 新消费面落地必须同票扩谓词，判据=消费谓词域非阈值键
// （apr/term/dist 配置漂移不入镜像面）。
const qDcd = `SELECT ts,venue,surface,uly,product_id,direction,strike,expiry,annualized_yield,min_size,max_size,spot,raw
	FROM md_dcd_product WHERE ts>$1
	AND (product_id=ANY($2) OR (venue='okx' AND direction='C' AND uly LIKE 'BTC-USD%')
		OR (venue='okx' AND direction='P' AND raw->>'notionalCcy'='USDT'))
	ORDER BY ts`

// evalFreshArms 「应在 SG 可见的 fin_opp_eval 行」谓词臂单源（O-52778——
// 增量镜像 qEvalFresh 与对账补漏 repairForwardGap 共吃同一份，禁抄
// 第二份漂移）。臂集：①fin_proposal 引用行（提案载体链）；②在册策略
// 自然键行（dirEntryGate 毕业闸读面——O-36961）；③币安 DCI 执行卡
// 双臂——A:proposed∧proposal_path='binance_exec_direct'（O-50205「评估
// 卡即提案载体」直消费链——投影缝根修：卡无提案引用无策略键，原谓词
// 结构性永不到 SG）；B:同自然键近 7 日内存在 exec_direct 版本行（任何
// verdict——卡在 OCI 转拒后 SG 单行镜像同步翻拒，陈旧 proposed 不得
// 残留喂执行件）。dualwrite=qEvalDual 全量不动。
const evalFreshArms = `(EXISTS (SELECT 1 FROM fin_proposal p WHERE p.eval_id=e.id)
	OR EXISTS (SELECT 1 FROM fin_strategy s WHERE s.state<>'retired'
		AND s.inst_id=e.inst_id AND s.template_ref=e.template
		AND s.direction=e.direction)
	OR (e.verdict='proposed' AND e.evidence->>'proposal_path'='binance_exec_direct')
	OR EXISTS (SELECT 1 FROM fin_opp_eval x
		WHERE x.inst_id=e.inst_id AND x.template=e.template AND x.direction=e.direction
		AND x.ts > now() - interval '7 days'
		AND x.evidence->>'proposal_path'='binance_exec_direct'))`

// O-36961：谓词加「在册策略自然键引用」臂——原仅 fin_proposal.eval_id 引用
// 行可达 SG，策略立项后 eval 臂续评新版（新 id 无提案引用）结构性永不投影
// →dirEntryGate 读陈行>72h 永判「评估行陈」entry_cond_defer（paper→probe
// 实证拦因第二断点）。在册=state<>'retired'（paper/probe/live/degraded 同
// 消费域——lifecycle 毕业闸唯一读面）；md 侧 fin_strategy 只读副本
// （md_1070 反向桥）行集小 EXISTS 廉价。
const qEvalFresh = `SELECT e.id,e.ts,e.inst_id,e.template,e.direction,e.gross_apr,e.net_apr,e.verdict,e.legs,e.evidence
	FROM fin_opp_eval e WHERE e.ts>$1 AND ` + evalFreshArms + ` ORDER BY e.ts`

const qProposalByID = `SELECT id,eval_id,inst_id,direction,net_apr,created_at,hypothesis_ref FROM fin_proposal WHERE id=ANY($1)`

const qEvalByID = `SELECT id,ts,inst_id,template,direction,gross_apr,net_apr,verdict,legs,evidence
	FROM fin_opp_eval WHERE id=ANY($1)`

const qMacroAll = `SELECT event_date,kind,title,source FROM md_macro_event ORDER BY event_date`

// O-99585：精确时刻层桥面——事件级小表全量 diff（received_ts 不参判，
// 源 upsert 恒刷=语义列才是内容面；event_ts NULL=无时刻如实搬）。
const qMacroTSAll = `SELECT event_key,kind,title,ccy,impact,src_date,src_time,src_tz,event_ts,source,received_ts
	FROM md_macro_event_ts ORDER BY event_key`

// dualwrite 旁写泵变体（T-0169 对拍期——无谓词全量搬运：SG 旧行为保真，旁写语义）。
const qTicksDual = `SELECT ts,venue,inst_id,last,bid,ask,vol_24h,recv_ts FROM md_ticks WHERE ts>$1 ORDER BY ts`
const qMarkIdxDual = `SELECT ts,venue,inst_id,channel,px,recv_ts FROM md_mark_index WHERE ts>$1 ORDER BY ts`
const qFundingDual = `SELECT ts,venue,inst_id,funding_rate,next_funding_rate,next_funding_ts,recv_ts FROM md_funding WHERE recv_ts>$1 ORDER BY recv_ts`
const qSignalDual = qSignal // 信号道双模同形（无谓词无水印——T-0272）
const qDcdDual = `SELECT ts,venue,surface,uly,product_id,direction,strike,expiry,annualized_yield,min_size,max_size,spot,raw
	FROM md_dcd_product WHERE ts>$1 ORDER BY ts`
const qEvalDual = `SELECT e.id,e.ts,e.inst_id,e.template,e.direction,e.gross_apr,e.net_apr,e.verdict,e.legs,e.evidence
	FROM fin_opp_eval e WHERE e.ts>$1 ORDER BY e.ts`

const qConfigAll = `SELECT key,value::text,generation,updated_at,updated_by FROM app_config ORDER BY key`

const uConfig = `INSERT INTO app_config(key,value,generation,updated_at,updated_by)
	VALUES($1,$2::jsonb,$3,$4::timestamptz,$5)
	ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value,generation=EXCLUDED.generation,
		updated_at=EXCLUDED.updated_at,updated_by=EXCLUDED.updated_by`

const dConfigGone = `DELETE FROM app_config WHERE key=ANY($1)`

// SG 落地面（镜像侧 upsert——per-table 键/新旧判照 D-0030 §六表）。

const uTicks = `INSERT INTO md_ticks(ts,venue,inst_id,last,bid,ask,vol_24h,recv_ts)
	VALUES($1::timestamptz,$2,$3,$4::numeric,$5::numeric,$6::numeric,$7::numeric,$8::timestamptz)
	ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last,bid=EXCLUDED.bid,
		ask=EXCLUDED.ask,vol_24h=EXCLUDED.vol_24h,recv_ts=EXCLUDED.recv_ts
	WHERE EXCLUDED.ts > md_ticks.ts`

const uMarkIdx = `INSERT INTO md_mark_index(ts,venue,inst_id,channel,px,recv_ts)
	VALUES($1::timestamptz,$2,$3,$4,$5::numeric,$6::timestamptz)
	ON CONFLICT (venue,inst_id,channel) DO UPDATE SET ts=EXCLUDED.ts,px=EXCLUDED.px,recv_ts=EXCLUDED.recv_ts
	WHERE EXCLUDED.ts > md_mark_index.ts`

const uSignal = `INSERT INTO md_signal(kind,key,val,meta,ts)
	VALUES($1,$2,$3::numeric,$4::jsonb,$5::timestamptz)
	ON CONFLICT (kind,key) DO UPDATE SET val=EXCLUDED.val,meta=EXCLUDED.meta,ts=EXCLUDED.ts
	WHERE EXCLUDED.ts > md_signal.ts`

const uDcd = `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,strike,expiry,
	annualized_yield,min_size,max_size,spot,raw)
	VALUES($1::timestamptz,$2,$3,$4,$5,$6,$7::numeric,$8::timestamptz,$9::numeric,$10::numeric,$11::numeric,$12::numeric,$13::jsonb)
	ON CONFLICT (venue,product_id) DO UPDATE SET ts=EXCLUDED.ts,surface=EXCLUDED.surface,uly=EXCLUDED.uly,
		direction=EXCLUDED.direction,strike=EXCLUDED.strike,expiry=EXCLUDED.expiry,
		annualized_yield=EXCLUDED.annualized_yield,min_size=EXCLUDED.min_size,max_size=EXCLUDED.max_size,
		spot=EXCLUDED.spot,raw=EXCLUDED.raw
	WHERE EXCLUDED.ts > md_dcd_product.ts`

const uFunding = `INSERT INTO md_funding(ts,venue,inst_id,funding_rate,next_funding_rate,next_funding_ts,recv_ts)
	VALUES($1::timestamptz,$2,$3,$4::numeric,$5::numeric,$6::timestamptz,$7::timestamptz)
	ON CONFLICT (venue,inst_id,ts) DO UPDATE SET recv_ts=now()
			WHERE md_funding.funding_rate IS DISTINCT FROM EXCLUDED.funding_rate
			   OR md_funding.recv_ts < now()-interval '60 seconds' -- T-0199：末次确认口径（阶梯序列 recv_ts 随确认帧鲜——funding_view 血统戳回分钟级）` // 同键同拍=同值（D-0030 §六表）

const uMacro = `INSERT INTO md_macro_event(event_date,kind,title,source)
	VALUES($1::date,$2,$3,$4)
	ON CONFLICT (event_date) DO UPDATE SET kind=EXCLUDED.kind,title=EXCLUDED.title,source=EXCLUDED.source`

const uMacroTS = `INSERT INTO md_macro_event_ts(event_key,kind,title,ccy,impact,src_date,src_time,src_tz,event_ts,source,received_ts)
	VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::timestamptz,$10,$11::timestamptz)
	ON CONFLICT (event_key) DO UPDATE SET kind=EXCLUDED.kind,title=EXCLUDED.title,
		ccy=EXCLUDED.ccy,impact=EXCLUDED.impact,src_date=EXCLUDED.src_date,
		src_time=EXCLUDED.src_time,src_tz=EXCLUDED.src_tz,event_ts=EXCLUDED.event_ts,
		source=EXCLUDED.source,received_ts=EXCLUDED.received_ts`

const uProposal = `INSERT INTO fin_proposal(id,eval_id,inst_id,direction,net_apr,created_at,hypothesis_ref)
	VALUES($1,$2,$3,$4,$5::numeric,$6::timestamptz,$7)
	ON CONFLICT (id) DO UPDATE SET eval_id=EXCLUDED.eval_id,inst_id=EXCLUDED.inst_id,
		direction=EXCLUDED.direction,net_apr=EXCLUDED.net_apr,created_at=EXCLUDED.created_at,
		hypothesis_ref=EXCLUDED.hypothesis_ref`

// 前向无 state 列组（D-0030 写权矩阵——lifecycle 唯一写方；不写=不触发 SG ev_proposal_sg，零回环）。

// T-0211：fin_opp_eval SG 侧=自然键单行镜像（md 正本已版本化 insert-only
// ——工单#19778 fin_0197 撤 UNIQUE，单行/键改本径手工 upsert 承载：upd CTE
// 同键且 ts 更新鲜→覆写内容保 id；键缺席→pick CTE 另发号 INSERT）。
// pick CTE 兜 PK 防撞：md id 被 SG 异键行占用（重灌序列回掷场景）→max(id)+1
// 另发号（不用 nextval——projector_rw 无序列 USAGE 位；投影臂=SG eval 唯一
// 写方，单写者下 max+1 无竞争）；同键占用/空位仍携 md id 落。
const uEval = `WITH upd AS (
	UPDATE fin_opp_eval e SET ts=$2::timestamptz,gross_apr=$6::numeric,net_apr=$7::numeric,
		verdict=$8,legs=$9::jsonb,evidence=$10::jsonb
	WHERE e.inst_id=$3 AND e.template=$4 AND e.direction=$5
		AND $2::timestamptz > e.ts
	RETURNING e.id),
pick AS (
	SELECT CASE WHEN EXISTS(SELECT 1 FROM fin_opp_eval x WHERE x.id=$1
		AND (x.inst_id,x.template,x.direction) IS DISTINCT FROM ($3,$4,$5))
		THEN (SELECT COALESCE(max(id),0)+1 FROM fin_opp_eval) ELSE $1 END AS id)
INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,gross_apr,net_apr,verdict,legs,evidence)
SELECT pick.id,$2::timestamptz,$3,$4,$5,$6::numeric,$7::numeric,$8,$9::jsonb,$10::jsonb FROM pick
WHERE NOT EXISTS (SELECT 1 FROM fin_opp_eval x
	WHERE x.inst_id=$3 AND x.template=$4 AND x.direction=$5)`

const uProposalReverse = `UPDATE fin_proposal SET state=$2,retire_reason=$3,retired_at=$4::timestamptz WHERE id=$1`

// batchExec 单事务批量落 SG（镜像写拍原子——断连半批不留）。rows=参数行构造器。
func batchExec(ctx context.Context, sg *pgxpool.Pool, stmt string, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}
	// T-0198：锁序归一（批内按冲突键序排——与 collector insertBatch 同律
	// 死锁结构性消除）；40P01 有界重试 ≤3 拍 jitter 兜底（消噪不根修面）。
	rows = append([][]any(nil), rows...)
	sort.SliceStable(rows, func(i, j int) bool { // 冲突键列序（args[1:] 起=venue,inst_id[,channel]——行首 ts 不入键）
		return fmt.Sprint(rows[i][1:]...) < fmt.Sprint(rows[j][1:]...)
	})
	for retry := 0; ; retry++ {
		tx, err := sg.Begin(ctx)
		if err != nil {
			return fmt.Errorf("mirror tx: %w", err)
		}
		b := &pgx.Batch{}
		for _, r := range rows {
			b.Queue(stmt, r...)
		}
		br := tx.SendBatch(ctx, b)
		var berr error
		for i := 0; i < len(rows); i++ {
			if _, err := br.Exec(); err != nil {
				berr = fmt.Errorf("mirror batch[%d/%d]: %w", i+1, len(rows), err)
				break
			}
		}
		_ = br.Close()
		if berr == nil {
			if err := tx.Commit(ctx); err != nil {
				return fmt.Errorf("mirror commit: %w", err)
			}
			return nil
		}
		_ = tx.Rollback(ctx)
		if !strings.Contains(berr.Error(), "40P01") || retry >= 3 {
			return berr
		}
		log.Printf("[projector] mirror 40P01 死锁 retry=%d/3: %v", retry+1, berr)
		time.Sleep(time.Duration(300*(retry+1)) * time.Millisecond) // sched-exempt-ok：死锁退避
	}
}

// T-0312 第九桥：md_regime_fact/memo append-only 按 id 增量（SG 自对 max(id)
// 水印径——无 wm 注册面；ON CONFLICT DO NOTHING 幂等）。
const qRegimeFact = `SELECT id,dim,stance,confidence,evidence,created_ts,valid_until
	FROM md_regime_fact ORDER BY id`
const qRegimeMemo = `SELECT id,ts,fact_id,memo FROM md_regime_memo ORDER BY id`
const uRegimeFact = `INSERT INTO md_regime_fact(id,dim,stance,confidence,evidence,created_ts,valid_until)
	VALUES($1,$2,$3,$4,$5::jsonb,$6,$7) ON CONFLICT (id) DO NOTHING`
const uRegimeMemo = `INSERT INTO md_regime_memo(id,ts,fact_id,memo)
	VALUES($1,$2,$3,$4) ON CONFLICT (id) DO NOTHING`
