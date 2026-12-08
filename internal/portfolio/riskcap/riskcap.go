// Package riskcap —— 风险单位帽约束层（工单O-54613 B2：shadow→active 桥）。
// 语义钦定=帽非目标：n_active ≤ f×E/R_unit（Vince 3.34 等价形）只缩不放——
// 现 sizing 低于帽=不动，超帽=裁到帽，帽<1 单位=拒开。f 源=config 键
// riskunit.fam.<tmpl>.f_active 逐族：键缺=缺帽（记 no_f_active 行+sizing
// 照旧，fail-open 过渡形不报假警）；键在=帽生效。E=NAV 同 shadow 径
// （md_equity_curve 48h 鲜窗）；nav=0/陈=帽不生效记量表行实报不虚构。
// 放大方向永禁；f 种子值钦定权归业主——本包只造机制不决定取值。
package riskcap

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/excell"
	"o/internal/portfolio/riskunit"
)

// GetF/GetRaw 配置读缝（config.Client.GetFloat/Get 同型——nil 时
// poolGetF 兜底走 app_config 直读，dcdexec 等无 cfg 域用）。
type GetF func(string) (float64, error)
type GetRaw func(string) (json.RawMessage, error)

// E 帽评估器——pool=ops_event 量表+NAV 读面。
type E struct {
	pool *pgxpool.Pool
	getF GetF
	get  GetRaw
}

func New(pool *pgxpool.Pool, getF GetF, get GetRaw) *E {
	if getF == nil {
		getF = poolGetF(pool)
	}
	return &E{pool: pool, getF: getF, get: get}
}

func poolGetF(pool *pgxpool.Pool) GetF {
	return func(k string) (float64, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var v float64
		err := pool.QueryRow(ctx,
			`SELECT (value#>>'{}')::float8 FROM app_config WHERE key=$1`, k).Scan(&v)
		return v, err
	}
}

// In 帽评估入参——一决策点一调用。
type In struct {
	Fam, Inst, Venue, Dir string
	SID                   string  // 审计标签（proposal=#N/strategy=#N）
	Want                  float64 // 现 sizing 产出的欲开名义
	UNot                  float64 // 调用方已知的单位名义（grid=line_notional；0=用解析值）
	Stop, Fric            float64 // dir 单腿 R_unit 运行时算入参（0=只走键源）
	UnitIsR               bool    // DCD 类有界族：单位名义=R_unit 自身（premium 计数口径）
	Active                bool    // false=dry-run 只记不裁；true=帽生效（键在才裁）
}

// Out 帽评估出参。
type Out struct {
	Eff              float64 // 生效名义（dry 恒=Want）
	RUnit, UNot      float64
	NWant, NCap      float64
	F, NAV           float64
	Src              string // fam_key/dir_stop+fric/inst_key/no_runit/nav_stale/no_f_active/ok
	Reject, Enforced bool
}

// ResolveRUnit 族口径 R_unit 解析序（自 lifecycle/riskunit_shadow.go 提升
// 单源化）：①riskunit.fam.<tmpl>.r_unit_usd 钦定种子 ②dir 单腿族
// （LegShape 注册表判形）=unit_notional×(结构止损+往返摩擦) ③inst 级键。
func ResolveRUnit(getF GetF, tmpl, inst string, stop, fric float64) (rUnit, uNot float64, src string) {
	cfgF := func(k string) float64 {
		v, err := getF(k)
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

// Eval 帽评估主径——dry/active 同件，差分=Eff 是否回写 sizing。
// 判序 fail-closed 链：r_unit 缺→no_runit 跳过；nav 陈/0→nav_stale 不生效；
// f 键缺→no_f_active 照旧；键在→n_cap=floor(fE/r_unit) 裁量。
func (e *E) Eval(ctx context.Context, in In) Out {
	out := Out{Eff: in.Want}
	rUnit, uNot, src := ResolveRUnit(e.getF, in.Fam, in.Inst, in.Stop, in.Fric)
	if in.UNot > 0 {
		uNot = in.UNot // 调用方钦定单位名义（grid=层名义）盖键源
	}
	if in.UnitIsR {
		uNot = rUnit
	}
	out.RUnit, out.UNot, out.Src = rUnit, uNot, src
	if rUnit <= 0 {
		out.Src = "no_runit"
		e.row(ctx, e.head(in), "裁量=", e.note(in, out, "no_runit"))
		return out
	}
	if uNot <= 0 {
		uNot, out.UNot = rUnit, rUnit // 单位名义未解→按 1R 计（保守向不虚构）
	}
	out.NAV = e.nav(ctx)
	if out.NAV <= 0 {
		out.Src = "nav_stale"
		e.row(ctx, e.head(in), "裁量=", e.note(in, out, "nav_stale"))
		return out
	}
	out.NWant = in.Want / uNot
	f, err := e.getF("riskunit.fam." + in.Fam + ".f_active")
	if err != nil || f <= 0 {
		out.Src = "no_f_active"
		e.row(ctx, e.head(in), "裁量=", e.note(in, out, "no_f_active"))
		return out
	}
	out.F = f
	out.NCap = math.Floor(riskunit.Units(out.NAV, f, rUnit))
	capN := out.NCap * uNot
	out.Reject = in.Want > 0 && capN < uNot
	mode := "dry"
	if in.Active {
		mode = "active"
		out.Enforced = true
		if out.Reject {
			out.Eff = 0
		} else {
			out.Eff = math.Min(in.Want, capN) // 只缩不放——低于帽原样
		}
	}
	e.row(ctx, e.head(in), "裁量=", e.note(in, out, mode))
	// margin 协同（spec：单仓 margin_use 估算超 MarginCapU 组合份额口径=
	// 另记量表行只记不闸——组合帽归 B3）：U=Σf$/(Σmargin$×N) 单件算，
	// margin$≈Want（1:1 名义估计）,f$=R_unit/f——Want/NAV 超 U 记行。
	if f > 0 && in.Want > 0 {
		if uEst := riskunit.MarginCapU([]float64{rUnit / f}, []float64{in.Want}); uEst > 0 && in.Want/out.NAV > uEst {
			e.row(ctx, e.head(in), "margin_over_u", fmt.Sprintf("%s margin_over_u margin_frac=%.4f cap_u=%.4f",
				e.head(in), in.Want/out.NAV, uEst))
		}
	}
	return out
}

// nav 分母权益（md_equity_curve 稳定币量 48h 鲜窗——shapeGateNav 同径口径）。
func (e *E) nav(ctx context.Context) float64 {
	var nav float64
	// O-70660：判决分母=稳定币量（业主裁 Q2）——ledger|report_daily
	// 按币簿记行稳定币种和；ccy='NAV' USD 聚合退居展示面。
	if err := e.pool.QueryRow(ctx, `SELECT COALESCE(sum(eq),0) FROM (
		SELECT DISTINCT ON (ccy) equity AS eq FROM md_equity_curve
		WHERE venue='ledger' AND src='report_daily'
		  AND ccy IN ('USDT','USDC','USD')
		  AND ts>now()-interval '48 hours'
		ORDER BY ccy, ts DESC) t`).Scan(&nav); err != nil {
		return 0
	}
	return nav
}

// head 量表行公共头（spec 钦定字段序：sid/fam/n_want/n_cap/r_unit/f/E/裁量）。
func (e *E) head(in In) string {
	return fmt.Sprintf("sid=%s fam=%s inst=%s venue=%s dir=%s", in.SID, in.Fam, in.Inst, in.Venue, in.Dir)
}

// note 量表行体——裁量段如实区分 dry/active/缺件态。
func (e *E) note(in In, out Out, verdict string) string {
	b := &strings.Builder{}
	fmt.Fprintf(b, "%s n_want=%.4f n_cap=%.4f r_unit=%.4f f=%.4f E=%.2f 裁量=%s",
		e.head(in), out.NWant, out.NCap, out.RUnit, out.F, out.NAV, verdict)
	fmt.Fprintf(b, " unit_n=%.4f want=%.4f eff=%.4f src=%s", out.UNot, in.Want, out.Eff, out.Src)
	if out.Src == "no_f_active" && out.NAV > 0 && out.RUnit > 0 && out.UNot > 0 {
		// 缺 f 键的反事实对照面：ref_f 网格下各 n_cap/裁量读数——
		// 「若帽生效」的判读输入，不钦定 f 值。
		fmt.Fprintf(b, " implied_f=%.4f", riskunit.FImplicit(out.NWant, out.RUnit, out.NAV))
		for _, rf := range e.refF() {
			nc := math.Floor(riskunit.Units(out.NAV, rf, out.RUnit))
			fmt.Fprintf(b, " dry@f%.2f:n_cap=%.0f_eff=%.2f", rf, nc, math.Min(in.Want, nc*out.UNot))
		}
	}
	return b.String()
}

func (e *E) refF() []float64 {
	if e.get != nil {
		if raw, err := e.get("riskunit.shadow.ref_f"); err == nil {
			var fs []float64
			if err := json.Unmarshal(raw, &fs); err == nil && len(fs) > 0 {
				return fs
			}
		}
	}
	return []float64{0.05, 0.10, 0.25}
}

// row 量表落账——head 前缀+tag 双谓词 24h 同窗幂等（重试拍不暴刷）;
// margin 行与主判行同 sid+fam,tag 分槽不互抑。
func (e *E) row(ctx context.Context, head, tag, note string) {
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM ops_event
		WHERE ticket='riskunit_cap' AND ts>now()-interval '24 hours'
		AND note LIKE $1 AND note LIKE $2`, head+"%", "%"+tag+"%").Scan(&n); err == nil && n > 0 {
		return
	}
	if _, err := e.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','riskunit_cap',$1)`, note); err != nil {
		fmt.Printf("[riskcap] 量表行写败: %v\n", err)
	}
}
