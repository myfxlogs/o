// hypsweep.go —— 假想卡评估覆盖筛查臂（工单O-49322 candidate→eval
// 断流泛化根修）。spec 钦定：「parked/proposed 假想卡须在
// fin_opp_eval 产 shadow 评行——verdict+evidence 含拒绝理由也行，
// 评不了也是评，零行才是病；按 state/族枚举泛化，21 张 parked 全应
// 被臂扫到，评不动的给拒绝行」。
//
// 病灶真相（诊断实证在案）：O-41394 三族臂本在产——fin_opp_eval md
// 正本 funding-extreme-fade 2083 行/mark-last-disloc-fade 31 行/
// xsec-perp-mom-basket 5 行全新鲜；spec 观察的「零行」=SG 镜像
// qEvalFresh 谓词（proposal∨active strategy 引用才投，O-36961）
// 结构性滤掉 pre-strategy 影子产出+探针计数键只认真臂 template。
// O-48087 探针补 md_eval_pulse 面已根修误火（deployed 00ec611c3444）。
// 本臂补 spec 泛化面：21 parked+3 proposed 卡中族/面无臂覆盖者落
// unevaluable 筛查行；已覆盖族跳过不 duplicate 不冒充。
//
// 命名空间隔离（spec「evals 键与探针计数键不一致→以真相为准，
// 不许两边各说各话」裁定=诚实分域）：筛行 template='hypcard:<family>'
// direction='hyp_screen'——与真臂产出 template 键域天然不相交：
// breed_stall/pulse/族沉默探针计数键只认真臂产出模板，筛行不喂
// 活性面也不解除「族卡→评估臂无主转换」真病灶的探针视野。inst_id=
// 'HYP-<hypothesis_id>' 卡级稳定键；evalgate 指纹闸同
// (inst,template,direction) verdict+net 未迁跳 INSERT——每卡一版史，
// 卡态离开 parked/proposed 即出扫描面（adopted 归批准径另件）。
package ossfam

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
)

const (
	hypScreenTplPrefix = "hypcard:"
	hypScreenDirection = "hyp_screen"
	hypScreenInstFmt   = "HYP-%d"
)

var hypSweepKeys = []string{
	"research.hyp_sweep.scan_interval_min",
	"research.hyp_sweep.coverage_fresh_d",
}

type sweepParams struct {
	ScanIv         time.Duration
	CoverageFreshD float64
}

// HypSweepRunner 假想卡筛查岗（md 池——fin_opp_hypothesis/fin_opp_eval
// 正本同池，研究域同池惯例）。
type HypSweepRunner struct{ *arm }

func NewHypSweepRunner(pool *pgxpool.Pool, cfg *config.Client) *HypSweepRunner {
	return &HypSweepRunner{newArm(pool, cfg, rejects.New("research", "hyp_sweep_missing_params", "hyp_sweep_write_err", "gate_kill"), "评估臂-hyp-sweep",
		"假想卡评估覆盖筛查臂（parked/proposed 假想卡→fin_opp_eval 影子筛行 hypcard:*——评不动 unevaluable 拒因行零行才是病，O-49322）",
		"hyp-sweep", hypScreenDirection)}
}

// AttachAlerter 挂业主告警通道（臂静默——T-0117 返修同径；具型返回保链）。
func (r *HypSweepRunner) AttachAlerter(a *notify.Alerter) *HypSweepRunner {
	r.arm.AttachAlerter(a)
	return r
}

// ScanOnce 单拍壳（工具/实证件消费——tick 本体私有语义不变）。
func (r *HypSweepRunner) ScanOnce(ctx context.Context) error {
	_, err := r.tick(ctx)
	return err
}

// Run 在岗（臂壳同构——注册+心跳+ticker 拍）。
func (r *HypSweepRunner) Run(ctx context.Context, errc chan<- error) {
	r.arm.Run(ctx, errc, r.tick)
}

// params 判据全 app_config 机读（缺/坏=fail-closed 不筛查不虚构判据）。
// 结构下界：scan_interval>0、coverage_fresh_d>0（覆盖鲜度窗——真臂
// 静默超窗=视同无覆盖，卡落筛行如实）。
func (r *HypSweepRunner) params() (sweepParams, error) {
	var p sweepParams
	iv, err := r.cfg.GetFloat(hypSweepKeys[0])
	if err != nil {
		return p, fmt.Errorf("%s: %w", hypSweepKeys[0], err)
	}
	fresh, err := r.cfg.GetFloat(hypSweepKeys[1])
	if err != nil {
		return p, fmt.Errorf("%s: %w", hypSweepKeys[1], err)
	}
	p.ScanIv = time.Duration(iv) * time.Minute
	p.CoverageFreshD = fresh
	if p.ScanIv <= 0 || p.CoverageFreshD <= 0 {
		return p, fmt.Errorf("判据下界违例 scan_iv=%v fresh_d=%.1f（结构下界）",
			p.ScanIv, p.CoverageFreshD)
	}
	return p, nil
}

// tick 单拍：gate→判据→族枚举筛查→批落表。返 scan_interval 作下拍距。
func (r *HypSweepRunner) tick(ctx context.Context) (time.Duration, error) {
	if k, err := r.cfg.GetBool("gate.kill.hyp_sweep"); err == nil && k {
		r.rej.Inc("gate_kill")
		return 0, nil
	}
	r.watch.SetBeat(24 * time.Hour)
	r.watch.Check(ctx)
	p, err := r.params()
	if err != nil {
		r.rej.Inc("hyp_sweep_missing_params")
		return 0, fmt.Errorf("判据缺位=不筛查（fail-closed）: %w", err)
	}
	rows, err := r.screen(ctx, p)
	if err != nil {
		r.rej.Inc("hyp_sweep_write_err")
		return 0, err
	}
	if err := r.commit(ctx, rows); err != nil {
		r.rej.Inc("hyp_sweep_write_err")
		return 0, err
	}
	// 产出语义：筛行候选>0=覆盖缺口在册 OK；全覆盖=合理零产出 Quiet
	// （卡新增/覆盖流失由下拍重枚举捕——事件非轮询语义同族臂先例）。
	if len(rows) > 0 {
		r.watch.OK()
	} else {
		r.watch.Quiet()
	}
	return p.ScanIv, nil
}

// screen 假想卡族枚举→覆盖判定→筛行批。覆盖判据=卡面族/面归一键
// （family∪surface∪surface 剥 '_template' 尾缀——trend_mech 卡面
// surface='trend_mech' 命中真臂 template='trend_mech' 实证链）任一
// 在 coverage_fresh_d 窗内有 fin_opp_eval 行=已覆盖跳过。真臂产出
// 键域=replace(template,'_','-') 全等——不 prefix 模糊配（前缀配
// 会把 vol-sell 卡错认 vol_sell_single_call 臂覆盖=假覆盖谎报）。
func (r *HypSweepRunner) screen(ctx context.Context, p sweepParams) ([]evalRow, error) {
	tplRows, err := r.pool.Query(ctx, `SELECT replace(template,'_','-'), max(ts)
		FROM fin_opp_eval GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	fresh := map[string]bool{}
	cutoff := time.Now().Add(-time.Duration(p.CoverageFreshD * 24 * float64(time.Hour)))
	for tplRows.Next() {
		var tpl string
		var last time.Time
		if err := tplRows.Scan(&tpl, &last); err != nil {
			tplRows.Close()
			return nil, err
		}
		if last.After(cutoff) {
			fresh[normKey(tpl)] = true
		}
	}
	tplRows.Close()
	if err := tplRows.Err(); err != nil {
		return nil, err
	}
	cardRows, err := r.pool.Query(ctx, `SELECT id,family,state,venue,surface,leg_primitives
		FROM fin_opp_hypothesis WHERE state IN ('parked','proposed') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	type card struct {
		id     int64
		family string
		state  string
		venue  string
		surf   string
		legs   []byte
	}
	var cards []card
	for cardRows.Next() {
		var c card
		if err := cardRows.Scan(&c.id, &c.family, &c.state, &c.venue, &c.surf, &c.legs); err != nil {
			cardRows.Close()
			return nil, err
		}
		cards = append(cards, c)
	}
	cardRows.Close()
	if err := cardRows.Err(); err != nil {
		return nil, err
	}
	var out []evalRow
	for _, c := range cards {
		keys := cardKeys(c.family, c.surf)
		covered := false
		for _, k := range keys {
			if fresh[k] {
				covered = true
				break
			}
		}
		if covered {
			continue // 真臂产出在窗内——卡已覆盖，不 duplicate 不冒充
		}
		out = append(out, evalRow{
			inst:     fmt.Sprintf(hypScreenInstFmt, c.id),
			template: hypScreenTplPrefix + normKey(c.family),
			verdict:  "unevaluable",
			legs:     legPrims(c.legs),
			evidence: map[string]any{
				"hypothesis_id":    c.id,
				"family":           c.family,
				"state":            c.state,
				"venue":            c.venue,
				"surface":          c.surf,
				"screen":           "no_fresh_eval_coverage",
				"coverage_keys":    keys,
				"coverage_fresh_d": p.CoverageFreshD,
				"reason":           "假想卡族/面无臂覆盖——unevaluable 筛查行（评不了也是评，零行才是病）",
				"ticket":           "O-49322",
			},
		})
	}
	return out, nil
}

// normKey 归一键（小写+_→-——与探针计数键同折叠向；hypcard: 前缀模板
// 与真臂 template 天然不相交故不入探针域，归一只为族内一致）。
func normKey(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", "-"))
}

// cardKeys 卡面覆盖键集：family∪surface∪双者剥 '_template'/'-template'
// 尾缀（老卡 surface='lending_spread_template' vs 真臂 template
// 'lending_spread' 命名漂移归并——剥尾缀才命中同面真评）。
func cardKeys(family, surface string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if k := normKey(s); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, s := range []string{family, surface} {
		add(s)
		add(strings.TrimSuffix(s, "_template"))
		add(strings.TrimSuffix(s, "-template"))
	}
	return out
}

// legPrims 卡 leg_primitives jsonb→原语名列（legs 列同义=卡原语名；
// 非词组/坏 json 如实空列不阻塞筛查）。
func legPrims(raw []byte) []string {
	var out []string
	if len(raw) == 0 {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return []string{}
	}
	return out
}
