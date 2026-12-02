// riskunit_shadow.go —— 风险单位 shadow 旁路（工单O-54602 B1：度量层——
// 每族新开仓事件并行计算「建议单位数 n vs 实际仓位」落 ops_event 量表行；
// 零反馈回路：读数不回流任何钱径决策，只供对拍/裁定用数）。
package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"o/internal/platform/excell"
	"o/internal/platform/legset"
	"o/internal/portfolio/riskunit"
)

const ruShadowEvery = 60 * time.Minute // 缺省拍距（riskunit.shadow.interval_min 可改）
const ruShadowLookback = "7 days"      // 扫描窗（dedup 闸兜底，宽窗只贵一行 EXISTS）

// riskunitShadowLoop 慢拍独立槽（paramIntakeLoop 同型——ctx 界内协程非野径）。
func (r *Runner) riskunitShadowLoop(ctx context.Context) {
	iv := ruShadowEvery
	if v, err := r.cfg.GetFloat("riskunit.shadow.interval_min"); err == nil && v > 0 {
		iv = time.Duration(v * float64(time.Minute))
	}
	tk := time.NewTicker(iv) // sched-exempt-ok 量表旁路慢拍（开仓事件无专用 ev 频道——复用 paramIntakeLoop 同型幂等重扫兜底径）
	defer tk.Stop()
	for {
		if err := r.riskunitShadowSweep(ctx); err != nil && ctx.Err() == nil {
			r.rej.Inc("riskunit_shadow")
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}

// riskunitShadowSweep 一拍两扫描面：①fin_strategy 新开仓（paper/probe/live 策略行=开仓决策事件）
// ②fin_position 新真仓（execution→strategy 族映射——真钱开仓另记一行）。
func (r *Runner) riskunitShadowSweep(ctx context.Context) error {
	if en, err := r.cfg.GetBool("riskunit.shadow.enabled"); err == nil && !en {
		return nil
	}
	nav := r.shapeGateNav(ctx) // NAV 读面同 shapeGate（缺=0 fail-closed——行内如实落 0）
	refF := r.shadowRefF()
	stop := legset.DirStopDefFrac // 缺省单源——lifecycle.dir.stop_frac 覆盖同 dirpaper 径
	if v, err := r.cfg.GetFloat("lifecycle.dir.stop_frac"); err == nil && v > 0 {
		stop = v
	}
	fric := legset.DirFricRtDefFrac // 往返摩擦缺省单源（lifecycle.friction_rt 覆写同键）
	if v, err := r.cfg.GetFloat("lifecycle.friction_rt"); err == nil && v > 0 {
		fric = v
	}
	rows, err := r.pool.Query(ctx, `SELECT id,template_ref,inst_id,COALESCE(venue,''),COALESCE(direction,''),COALESCE(notional_usd,0)
		FROM fin_strategy WHERE created_at>now()-'`+ruShadowLookback+`'::interval ORDER BY id`)
	if err != nil {
		return fmt.Errorf("shadow scan strategies: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		var tmpl, inst, venue, dir string
		var notional float64
		if err := rows.Scan(&sid, &tmpl, &inst, &venue, &dir, &notional); err != nil {
			return err
		}
		key := fmt.Sprintf("sid=%d:", sid)
		dup, err := r.shadowDup(ctx, key)
		if err != nil || dup {
			continue
		}
		rUnit, uNot, src := r.resolveRUnit(tmpl, inst, stop, fric)
		if rUnit <= 0 {
			r.rej.Inc("riskunit_shadow_no_runit")
			continue
		}
		units := 0.0
		if uNot > 0 {
			units = notional / uNot
		}
		if err := r.shadowWrite(ctx, key+r.shadowNote(tmpl, inst, venue, dir, notional, units, rUnit, nav, src, refF)); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return r.shadowPositions(ctx, nav, refF)
}

// shadowPositions 真仓面——fin_position opened_at 近窗行（execution→strategy_ref→template
// 族映射，venue/inst 读位行自身）。
func (r *Runner) shadowPositions(ctx context.Context, nav float64, refF []float64) error {
	rows, err := r.pool.Query(ctx, `SELECT p.id,p.inst_id,COALESCE(s.template_ref,''),COALESCE(s.venue,''),COALESCE(s.direction,''),COALESCE(p.notional_usd,0)
		FROM fin_position p LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state='open' AND p.opened_at>now()-'`+ruShadowLookback+`'::interval ORDER BY p.id`)
	if err != nil {
		return fmt.Errorf("shadow scan positions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var inst, tmpl, venue, dir string
		var notional float64
		if err := rows.Scan(&pid, &inst, &tmpl, &venue, &dir, &notional); err != nil {
			return err
		}
		key := fmt.Sprintf("pid=%d:", pid)
		dup, err := r.shadowDup(ctx, key)
		if err != nil || dup {
			continue
		}
		rUnit, uNot, src := r.resolveRUnit(tmpl, inst, 0, 0)
		if rUnit <= 0 {
			r.rej.Inc("riskunit_shadow_no_runit")
			continue
		}
		units := 0.0
		if uNot > 0 {
			units = notional / uNot
		}
		if err := r.shadowWrite(ctx, key+r.shadowNote(tmpl, inst, venue, dir, notional, units, rUnit, nav, src, refF)); err != nil {
			return err
		}
	}
	return rows.Err()
}

// resolveRUnit 族口径 R_unit 解析序：①riskunit.fam.<tmpl>.r_unit_usd 钦定种子
// ②dir 单腿族（LegShape 注册表判形非字面量）=unit_notional×(结构止损+往返摩擦)
// ——canonical 口径「结构出场最坏+滑点」③inst 级键 riskunit.inst.<inst>.r_unit_usd。
func (r *Runner) resolveRUnit(tmpl, inst string, stop, fric float64) (rUnit, uNot float64, src string) {
	cfgF := func(k string) float64 {
		v, err := r.cfg.GetFloat(k)
		if err != nil {
			return 0
		}
		return v
	}
	if tmpl != "" {
		if rUnit = cfgF("riskunit.fam." + tmpl + ".r_unit_usd"); rUnit > 0 {
			src = "fam_key"
		}
		uNot = cfgF("riskunit.fam." + tmpl + ".unit_notional_usd")
		if rUnit <= 0 && uNot > 0 && stop > 0 {
			if sh, ok := excell.LegShapeOf(tmpl); ok && (sh == excell.ShapeOKXSingleLeg || sh == excell.ShapeCFDSingleLeg) {
				rUnit, src = uNot*(stop+fric), "dir_stop+fric"
			}
		}
	}
	if rUnit <= 0 {
		if rUnit = cfgF("riskunit.inst." + inst + ".r_unit_usd"); rUnit > 0 {
			src = "inst_key"
		}
	}
	if uNot <= 0 {
		uNot = cfgF("riskunit.inst." + inst + ".unit_notional_usd")
	}
	return
}

// shadowNote 量表行 note 体——k=v 单串（审计/研究席 grep 直读）。
func (r *Runner) shadowNote(tmpl, inst, venue, dir string, notional, units, rUnit, nav float64, src string, refF []float64) string {
	b := &strings.Builder{}
	fmt.Fprintf(b, "fam=%s inst=%s venue=%s dir=%s notional=%.4f unit_n=%.4f r_unit=%.4f src=%s",
		tmpl, inst, venue, dir, notional, units, rUnit, src)
	if nav > 0 {
		fmt.Fprintf(b, " nav=%.2f implied_f=%.4f margin_use=%.2f", nav, riskunit.FImplicit(units, rUnit, nav), notional)
	} else {
		b.WriteString(" nav=0 implied_f=unset margin_use=0")
	}
	for _, f := range refF {
		fmt.Fprintf(b, " n@f%.2f=%.3f", f, riskunit.Units(nav, f, rUnit))
	}
	return b.String()
}

func (r *Runner) shadowRefF() []float64 {
	raw, err := r.cfg.Get("riskunit.shadow.ref_f")
	if err != nil {
		return []float64{0.05, 0.10, 0.25}
	}
	var fs []float64
	if err := json.Unmarshal(raw, &fs); err != nil || len(fs) == 0 {
		return []float64{0.05, 0.10, 0.25}
	}
	return fs
}

func (r *Runner) shadowDup(ctx context.Context, key string) (bool, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM ops_event
		WHERE ticket='riskunit_shadow' AND note LIKE $1`, key+"%").Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Runner) shadowWrite(ctx context.Context, note string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','riskunit_shadow',$1)`, note)
	return err
}
