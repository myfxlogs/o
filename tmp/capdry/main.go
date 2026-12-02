// capdry —— 风险单位帽反事实回放工具（O-54613 spec-反事实先行闸）：
// 生产近窗 fin_strategy 开仓 sizing 逐笔过 riskcap.Eval dry 径，
// 落 riskunit_cap 量表行（sid=replay#<sid> 如实标回放源非产线拍）
// ——判读输入：帽生效裁减量/拒开/no_f_active 分布对拍 sizing 正确性。
// 只读决策面+量表写面，零 sizing/钱径触。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/portfolio/riskcap"
)

func main() {
	dsn := flag.String("dsn", "", "FIN_PG_DSN")
	days := flag.Int("days", 30, "回放窗天数")
	flag.Parse()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT s.id,s.inst_id,s.template_ref,
		COALESCE(s.venue,'okx'),COALESCE(s.direction,''),s.notional_usd,s.state
		FROM fin_strategy s
		WHERE s.entered_at>now()-make_interval(days=>$1)
		ORDER BY s.entered_at`, *days)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()
	e := riskcap.New(pool, nil, nil)
	var n, cut, rej, nof, noru int
	for rows.Next() {
		var sid int64
		var inst, tmpl, venue, dir, state string
		var notional float64
		if err := rows.Scan(&sid, &inst, &tmpl, &venue, &dir, &notional, &state); err != nil {
			log.Fatal(err)
		}
		out := e.Eval(ctx, riskcap.In{
			Fam: tmpl, Inst: inst, Venue: venue, Dir: dir,
			SID: fmt.Sprintf("replay#%d(%s)", sid, state), Want: notional,
		})
		n++
		switch {
		case out.Src == "no_runit":
			noru++
		case out.Src == "no_f_active":
			nof++
		case out.Reject:
			rej++
		case out.NCap < out.NWant:
			cut++
		}
		fmt.Printf("#%d %-18s %-24s want=%.0f n_want=%.2f n_cap=%.2f r_unit=%.2f f=%.3f src=%s\n",
			sid, inst, tmpl, notional, out.NWant, out.NCap, out.RUnit, out.F, out.Src)
	}
	fmt.Printf("── capdry 判读：回放 %d 笔——拒开=%d 裁量=%d no_f_active=%d no_runit=%d\n", n, rej, cut, nof, noru)
}
