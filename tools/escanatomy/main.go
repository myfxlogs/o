// escanatomy —— O-69200 件①升件解剖快照器：7d 全量升件按「类×源」
// 拆解（量/复火近似=distinct scope/未决/滞留龄中位）upsert 进
// fin_esc_anatomy——预算初值与复火治理的事实底座。用法：
//
//	DB_DSN=<pg> go run ./tools/escanatomy
//
// 产出=fin_esc_anatomy 当日快照行（anatomy_date=UTC 当日，重跑覆写
// 同键——快照语义非 append）；stdout 打印类×源表供人工/唤知取证。
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// producerCASE note 首词机读簇——与 fin_0331 头注/解剖报告同口径。
const producerCASE = `CASE
  WHEN e.note LIKE 'mkts %' THEN 'mktstruct'
  WHEN e.note LIKE 'vcen %' OR e.note LIKE 'vcen-digest%' THEN 'instcensus'
  WHEN e.note LIKE '%ledger_diff%' OR e.note LIKE '%账实差%' OR e.note LIKE '%残差%' THEN 'diff_brief'
  WHEN e.note LIKE '%deploy%' OR e.note LIKE '%部署%' OR e.note LIKE '%CI%' THEN 'deploy_watch'
  WHEN e.note LIKE '%landq%' OR e.note LIKE '%落地%' THEN 'land_queue'
  WHEN e.note LIKE '%dispatch%' OR e.note LIKE '%派发%' OR e.note LIKE '%desk_orphan%' THEN 'dispatch'
  WHEN e.note LIKE '%newsguard%' OR e.note LIKE '%黑天鹅%' THEN 'newsguard'
  ELSE 'other' END`

const anatomySQL = `
WITH prod AS (
  SELECT e.esc_class, e.esc_scope, ` + producerCASE + ` AS producer
  FROM ops_event e
  WHERE e.event='升件' AND e.ts>now()-interval '7 days'
),
agg AS (
  SELECT esc_class, producer, count(*) n7, count(DISTINCT esc_scope) scopes
  FROM prod GROUP BY 1,2
),
n24 AS (
  SELECT esc_class,
    ` + producerCASE + ` AS producer, count(*) n24
  FROM ops_event e
  WHERE e.event='升件' AND e.ts>now()-interval '24 hours'
  GROUP BY 1,2
),
pend AS (
  SELECT esc_class,
    CASE
      WHEN note LIKE 'mkts %' OR note LIKE 'mktsdigest%' THEN 'mktstruct'
      WHEN note LIKE 'vcen %' OR note LIKE 'vcen-digest%' THEN 'instcensus'
      WHEN note LIKE '%ledger_diff%' OR note LIKE '%账实差%' OR note LIKE '%残差%' THEN 'diff_brief'
      WHEN note LIKE '%deploy%' OR note LIKE '%部署%' OR note LIKE '%CI%' THEN 'deploy_watch'
      WHEN note LIKE '%landq%' OR note LIKE '%落地%' THEN 'land_queue'
      WHEN note LIKE '%dispatch%' OR note LIKE '%派发%' OR note LIKE '%desk_orphan%' THEN 'dispatch'
      WHEN note LIKE '%newsguard%' OR note LIKE '%黑天鹅%' THEN 'newsguard'
      ELSE 'other' END AS producer,
    count(*) pn,
    percentile_cont(0.5) WITHIN GROUP (ORDER BY age_s) lage
  FROM ops_esc_pending GROUP BY 1,2
)
SELECT a.esc_class, a.producer, COALESCE(n.n24,0), a.n7, a.scopes,
       COALESCE(p.pn,0), COALESCE(p.lage,0),
       (SELECT (ac.value#>>'{}')::int FROM app_config ac
         WHERE ac.key='esc.budget.'||a.esc_class)
FROM agg a
LEFT JOIN n24 n ON n.esc_class=a.esc_class AND n.producer=a.producer
LEFT JOIN pend p ON p.esc_class=a.esc_class AND p.producer=a.producer
ORDER BY a.n7 DESC`

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "pg:", err)
		os.Exit(1)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, anatomySQL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "anatomy:", err)
		os.Exit(1)
	}
	type rec struct {
		class, producer          string
		n24, n7, scopes, pending int
		lageH                    float64
		budget                   *int
	}
	var recs []rec
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.class, &r.producer, &r.n24, &r.n7, &r.scopes,
			&r.pending, &r.lageH, &r.budget); err != nil {
			fmt.Fprintln(os.Stderr, "scan:", err)
			os.Exit(1)
		}
		r.lageH = float64(int(r.lageH*10+0.5)) / 10
		recs = append(recs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "rows:", err)
		os.Exit(1)
	}

	today := time.Now().UTC().Format("2006-01-02")
	for _, r := range recs {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_esc_anatomy
			(anatomy_date,esc_class,producer,n_24h,n_7d,scopes_7d,pending_n,pend_age_med_h,budget_daily)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (anatomy_date,esc_class,producer) DO UPDATE SET
			n_24h=EXCLUDED.n_24h, n_7d=EXCLUDED.n_7d, scopes_7d=EXCLUDED.scopes_7d,
			pending_n=EXCLUDED.pending_n, pend_age_med_h=EXCLUDED.pend_age_med_h,
			budget_daily=EXCLUDED.budget_daily, ts=now()`,
			today, r.class, r.producer, r.n24, r.n7, r.scopes, r.pending, r.lageH, r.budget); err != nil {
			fmt.Fprintln(os.Stderr, "upsert:", err)
			os.Exit(1)
		}
	}

	fmt.Printf("anatomy_date=%s rows=%d\n", today, len(recs))
	fmt.Printf("%-22s %-12s %6s %6s %6s %6s %8s %6s\n",
		"esc_class", "producer", "n24h", "n7d", "scopes", "pend", "age_h", "budget")
	for _, r := range recs {
		b := "-"
		if r.budget != nil {
			b = fmt.Sprint(*r.budget)
		}
		fmt.Printf("%-22s %-12s %6d %6d %6d %6d %8.1f %6s\n",
			r.class, r.producer, r.n24, r.n7, r.scopes, r.pending, r.lageH, b)
	}
}
