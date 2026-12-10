// fasttrack.go —— O-41014 快窗信号 probe 直通径（方向族 edge 测量装置）：
// eval 极值判词∧dir 族白名单→mint state='probe' 小仓跳 paper 证明窗。
// 只越 paper 证明窗——confGate/entryGate/armed_ttl/stop-loss/dd/并发闸
// 全继承原样（armed≠open：入场条件到点 openProbe 才开仓）。
// 测量装置非快线：probe P&L 归举一反三/评估域裁方向族生死，本件不主张 edge。
package lifecycle

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5"

	"o/internal/platform/decision"
	"o/internal/platform/excell"
	"o/internal/platform/execfam"
)

// admitProp 提案行快照（admitProposals 循环共用——自 run.go 局部型提升
// 包级：commitMint/fasttrack 判定同吃一形）。
type admitProp struct {
	id, evalID int64
	inst       string
	dir        string
	tmpl       string
	netApr     float64
	venue      string
	ageBars    *int64 // evidence.signal_age_bars（NULL=未知——O-52777 新鲜闸）
	ageKnown   *bool  // evidence.signal_age_known（false=龄不可证=不鲜）
	hypRef     *int64 // O-54617 假想卡血缘锚（NULL=无血缘来源——史谱不补填合法零值）
}

// fasttrackTmplOK 直通资格=dir 族∩单腿 exec 形∩真单径在册，三面单源
// 推导（O-71050 根修——原硬编码白名单「mt5_dir_mom 例外不收：CFD 腿
// 无方向真单径」理由时序颠倒已被推翻：排除 commit fcb9e67be
// 2026-11-26 07:27 早于 cfdOpen 真单径落位 354a84943 同日 16:13
// O-41368；family_manifest 载 mt5_dir_mom=live/cfd_single/exness
// 「live可达」在案）：
//
//	① execfam.LiveReachable=family_manifest terminal=live（真执行径
//	  唯一真源——paper_only/骨架族结构性出局）；
//	② excell.LegShapeOf 单腿形（ShapeOKXSingleLeg/ShapeCFDSingleLeg
//	  ——双腿/篮/DCD/grid_bot/xvenue 形出局，同原「单腿 perp」语义）；
//	③ direction∈{long_perp,short_perp} 词闸在 eligible() 另判——
//	  xsec 篮复合词/funding-hedge 对腿词/perp_fade 异词全拒不株连。
//
// 现册推导集={dir_perp_mom,perp-trend-daily,mt5_dir_mom}——live 单腿
// 形族恰为方向动量三族；未来族升 live+单腿形自动入册、降 paper_only
// 自动出册，白名单语义随能力登记自校正不再手维护。
func fasttrackTmplOK(tmpl string) bool {
	if !execfam.LiveReachable(tmpl) {
		return false
	}
	s, ok := excell.LegShapeOf(tmpl)
	return ok && (s == excell.ShapeOKXSingleLeg || s == excell.ShapeCFDSingleLeg)
}

// fasttrackParams 直通阈件包（probe.fasttrack_*——fin_0265 种键
// fail-closed：enabled 缺/假=全走 paper；enabled 真但 score/notional/
// maxOpen 缺坏=本拍直通关断走 paper 不炸主径）。
type fasttrackParams struct {
	enabled bool
	score   float64 // 强度阈=提案 net_apr（fin_opp_eval 实有机读字段——
	// S0 定标：dir_perp_mom 30d proposed eval 分布 p90≈8.19/p95≈10.43
	// （生产实读 154 行）——缺省 8.0=极值档 top~10%，非拍脑袋数）
	notional float64
	maxOpen  int64
	open     int // 本拍已直通数（allow 消费槽——后置闸拦=槽漏向保守向）
}

// fasttrackLoad 阈件装载（enabled 读败=关；余键缺坏=关+判词——
// 直通是岔路不是主径，件坏不拖 paper 开户拍）。
func fasttrackLoad(getF func(string) (float64, error), getB func(string) (bool, error), getI func(string) (int64, error)) fasttrackParams {
	p := fasttrackParams{}
	en, err := getB("probe.fasttrack_enabled")
	if err != nil || !en {
		return p
	}
	sc, err1 := getF("probe.fasttrack_score")
	nt, err2 := getF("probe.fasttrack_notional_usd")
	mo, err3 := getI("probe.fasttrack_max_open")
	if err1 != nil || err2 != nil || err3 != nil || sc <= 0 || nt <= 0 || mo <= 0 {
		log.Printf("[lifecycle] fasttrack 阈件缺坏（score/notional/maxOpen——本拍直通关断走 paper）")
		return p
	}
	p.enabled, p.score, p.notional, p.maxOpen = true, sc, nt, mo
	return p
}

// eligible 直通资格判（O-52777 spec-7——onset∩fasttrack 族改新鲜判：
// enabled∧方向∈{long,short}∧新鲜初现∧有空槽，不再看 net_apr≥score；
// 他族沿用 score 判零变。槽位分配另归 allotFasttrack——本件不耗槽）。
func (p *fasttrackParams) eligible(x admitProp, omax int64) bool {
	if !p.enabled || !fasttrackTmplOK(x.tmpl) {
		return false
	}
	if x.dir != "long_perp" && x.dir != "short_perp" {
		return false
	}
	if onsetEntryTmpl[x.tmpl] {
		return x.fresh(omax)
	}
	return x.netApr >= p.score
}

// fnv64 提案 id 确定性哈希（FNV-1a——槽位无偏分配序，可复现可测；
// 禁 id 序/字典序：研究臂按 inst 字典序扫描→id 序=字典序偏置）。
func fnv64(id int64) uint64 {
	h := fnv.New64a()
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(id))
	_, _ = h.Write(b[:])
	return h.Sum64()
}

// allotFasttrack 槽位无偏分配（O-52777 spec-8）：合格候选多于空槽时
// 按 FNV-1a(id) 哈希序取前 K——未中签者照常开 paper（对照簿）；
// 后置闸拦下中签者=槽漏向保守向不虚报容量。
func (p *fasttrackParams) allotFasttrack(ps []admitProp, omax int64) map[int64]bool {
	win := map[int64]bool{}
	if !p.enabled || int64(p.open) >= p.maxOpen {
		return win
	}
	var elig []admitProp
	for _, x := range ps {
		if p.eligible(x, omax) {
			elig = append(elig, x)
		}
	}
	sort.Slice(elig, func(i, j int) bool { return fnv64(elig[i].id) < fnv64(elig[j].id) })
	for i, x := range elig {
		if int64(p.open)+int64(i) >= p.maxOpen {
			break
		}
		win[x.id] = true
	}
	return win
}

// probeFasttrackCount 在册直通 probe 数（并发闸基线——criteria
// fasttrack 旗标=直通件唯一真源，paper 晋升 probe 不沾此径）。
func (r *Runner) probeFasttrackCount(ctx context.Context) int {
	var n int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_strategy
		 WHERE state='probe' AND criteria->>'fasttrack'='true'`).Scan(&n); err != nil {
		return 0 // 读败=按零计——allow 内 maxOpen 闸仍兜底不放大
	}
	return n
}

// commitMint 提案→策略开户提交件（paper/fasttrack-probe 双态同件——
// 自 run.go admitProposals 尾段提升：同键去重吸收/transition 留痕/
// armed 回写/decision 决策行/日志全同构，差分=state+notional+reason+
// paper 摩擦估计（probe 真钱径不估 paper 成本——零触）。
// 返回 absorbed=true=同键 active 行在挂（提案 armed 复用不叠仓）。
func (r *Runner) commitMint(ctx context.Context, x admitProp, state string,
	notional float64, isFT bool, minH, minNet, maxDD float64) (bool, error) {
	crit := map[string]any{"min_hours": minH, "min_net": minNet, "max_dd": maxDD}
	if isFT {
		crit["fasttrack"] = true
	}
	if cls := execfam.EvidenceClass(x.tmpl); cls != "" {
		crit["evidence_class"] = cls // O-70590：族属判据入策略元数据——promote 分轨读快照不散判词
	}
	critJ, _ := json.Marshal(crit)
	var sid int64
	absorbed := false
	// O-99910：开户三写原子化——fin_strategy+fin_strategy_transition+
	// fin_proposal armed 同事务；任一写败整体回滚不留半开户孤儿行。
	// chargePaperFriction/decision.WriteEsc 写败本就容忍（记账附属非开户本体），
	// 维持提交后径不入事务。
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,proposal_ref,state,notional_usd,criteria,direction,venue,hypothesis_ref)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (venue,inst_id,direction,template_ref) WHERE state<>'retired' DO NOTHING
			RETURNING id`, x.inst, x.tmpl, x.id, state, notional, critJ, x.dir, x.venue, x.hypRef).Scan(&sid)
		if err != nil {
			if err.Error() == "no rows in result set" {
				if _, err := tx.Exec(ctx,
					"UPDATE fin_proposal SET state='fin_armed' WHERE id=$1", x.id); err != nil {
					return err
				}
				absorbed = true
				return nil
			}
			r.rej.Inc("write_err")
			return err
		}
		reason := "验证官提案过阈→paper 沙箱开户"
		if isFT {
			reason = "验证官提案过阈+强度极值→probe 直通小仓（fasttrack——跳 paper 证明窗，执行侧闸原样）"
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fin_strategy_transition(strategy_id,from_state,to_state,reason)
			VALUES($1,'proposed',$2,$3)`, sid, state, reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			"UPDATE fin_proposal SET state='fin_armed' WHERE id=$1", x.id); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if absorbed {
		log.Printf("[lifecycle] %s %s 同键 active 行在挂——提案 armed 复用不叠仓", x.inst, x.dir)
		return true, nil
	}
	if !isFT {
		r.chargePaperFriction(ctx, sid, x.venue, x.inst, notional) // T-0521：开户即扣估计往返摩擦（paper 径专属——probe 真钱仓不估沙箱成本）
	}
	payload := map[string]any{
		"proposal_id": x.id, "eval_id": x.evalID, "net_apr": x.netApr,
		"template": x.tmpl, "direction": x.dir, "inst_id": x.inst,
		"notional_usd": notional, "state": state, "criteria": json.RawMessage(critJ)}
	if isFT {
		payload["fasttrack"] = true
	}
	decision.WriteEsc(ctx, r.pool, decision.Row{
		Domain: "fin", Actor: "lifecycle", RefID: strconv.FormatInt(sid, 10),
		Action: "open",
		Reason: fmt.Sprintf("提案过阈→%s 开户（proposal=#%d eval=#%d 期望 net_apr=%.4f）",
			state, x.id, x.evalID, x.netApr),
		Payload: payload})
	log.Printf("[lifecycle] #%d %s %s 开户 notional=%.0f", sid, x.inst, state, notional)
	return false, nil
}
