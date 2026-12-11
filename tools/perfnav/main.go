// perfnav —— O-100003 B6 查询面 CLI（spec§6：RPC/CLI 查询面必须
// 暴露 strike/input/flow/baseline/attribution 与证据字段——禁
// 只报总数）。只读零写。
//
// 用法：DB_DSN=... go run ./tools/perfnav <cmd>
//
//	strikes [n]      近 n 日 strike 行（默认 7）——六指标分列
//	strike <date>    单日 strike+input 腿明细+flows+baseline+
//	                 attribution（证据字段全列：source_ts/
//	                 price_source/earn_recon/net_group/scope_state）
//	report [date]    report 分列行——performance NAV/owner_total/
//	                 managed_deployable/unresolved_valuation/
//	                 unresolved_accrued_income/capital_scope 四态计数
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"o/internal/ledger/perfnav"
)

func ratStr(v any) string {
	switch r := v.(type) {
	case nil:
		return "-"
	case *big.Rat:
		if r == nil {
			return "-"
		}
		return perfnav.RatDecimal(r, 8)
	case string:
		if q, err := perfnav.ParseRat(r); err == nil && q != nil {
			return perfnav.RatDecimal(q, 8)
		}
		return r
	default:
		return fmt.Sprintf("%v", v)
	}
}

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "DB_DSN:", err)
		os.Exit(2)
	}
	defer pool.Close()
	cmd := "strikes"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "strikes":
		n := 7
		if len(os.Args) > 2 {
			fmt.Sscanf(os.Args[2], "%d", &n)
		}
		cmdStrikes(ctx, pool, n)
	case "strike":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "用法: perfnav strike <YYYY-MM-DD>")
			os.Exit(2)
		}
		cmdStrike(ctx, pool, os.Args[2])
	case "report":
		cmdReport(ctx, pool, len(os.Args) > 2)
	default:
		fmt.Fprintln(os.Stderr, "未知子命令:", cmd)
		os.Exit(2)
	}
}

// cmdStrikes 近 n 日 strike 分列行——nav_date/state/nav_per_unit/
// owner_total/managed_deployable/unresolved_valuation/
// unresolved_accrued_income/baseline/unresolved_items/missing 数。
func cmdStrikes(ctx context.Context, pool *pgxpool.Pool, n int) {
	rows, err := pool.Query(ctx, `SELECT nav_date, state, nav_per_unit,
		owner_total_assets_usd, managed_deployable_capital_usd,
		unresolved_valuation_usd, unresolved_accrued_income_usd,
		baseline_id, COALESCE(jsonb_array_length(unresolved_items),0),
		COALESCE(jsonb_array_length(missing_legs),0), input_snapshot_hash
		FROM fin_perf_nav_strike ORDER BY nav_date DESC LIMIT $1`, n)
	if err != nil {
		fmt.Fprintln(os.Stderr, "strikes:", err)
		os.Exit(1)
	}
	defer rows.Close()
	fmt.Printf("%-12s %-20s %14s %14s %14s %10s %10s %-18s %4s %4s %s\n",
		"nav_date", "state", "nav_per_unit", "owner_total", "managed_dep",
		"unres_val", "unres_accr", "baseline", "unres", "miss", "hash")
	for rows.Next() {
		var nd time.Time
		var st, bl, hash string
		var npu, ot, md, uv, uai any
		var unresN, missN int
		if err := rows.Scan(&nd, &st, &npu, &ot, &md, &uv, &uai, &bl,
			&unresN, &missN, &hash); err != nil {
			fmt.Fprintln(os.Stderr, "scan:", err)
			os.Exit(1)
		}
		fmt.Printf("%-12s %-20s %14s %14s %14s %10s %10s %-18s %4d %4d %.12s\n",
			nd.Format("2006-01-02"), st, ratStr(npu), ratStr(ot), ratStr(md),
			ratStr(uv), ratStr(uai), bl, unresN, missN, hash)
	}
}

// cmdStrike 单日全要素——strike 头+input 腿（证据字段）+flows+
// baseline+attribution。
func cmdStrike(ctx context.Context, pool *pgxpool.Pool, date string) {
	nd, err := time.Parse("2006-01-02", date)
	if err != nil {
		fmt.Fprintln(os.Stderr, "date 解析:", err)
		os.Exit(2)
	}
	r, err := perfnav.GetStrike(ctx, pool, nd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "GetStrike:", err)
		os.Exit(1)
	}
	if r == nil {
		fmt.Println("无 strike 行:", date)
		return
	}
	fmt.Printf("strike nav=%s state=%s basis=%s baseline=%s hash=%s\n",
		r.NavDate.Format("2006-01-02"), r.State, r.EnumerationBasis,
		r.BaselineID, r.InputSnapshotHash)
	fmt.Printf("  assets=%s liab=%s net=%s units=%s nav_per_unit=%s\n",
		ratStr(r.TotalAssetsUSD), ratStr(r.TotalLiabUSD),
		ratStr(r.TotalNetAssetsUSD), ratStr(r.UnitsOutstanding),
		ratStr(r.NavPerUnit))
	fmt.Printf("  owner_total=%s managed_deployable=%s unres_val=%s unres_accr=%s\n",
		ratStr(r.OwnerTotalAssetsUSD), ratStr(r.ManagedDeployableCapitalUSD),
		ratStr(r.UnresolvedValUSD), ratStr(r.UnresolvedAccruedIncomeUSD))
	if len(r.MissingLegs) > 0 {
		b, _ := json.Marshal(r.MissingLegs)
		fmt.Printf("  missing_legs=%s\n", b)
	}
	// input 腿明细——证据字段全列。
	lrows, err := pool.Query(ctx, `SELECT venue, account_id, asset, asset_qty,
		price_usd, source_type, source_ts, scope_state, valuation_model,
		confidence, net_group, net_role, leg_key, net_counted,
		capital_class, scope_deployable, price_source,
		earn_recon IS NOT NULL, evidence_ref
		FROM fin_perf_nav_input WHERE nav_date=$1 ORDER BY account_id, asset, leg_key`,
		nd.Format("2006-01-02"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "input:", err)
		os.Exit(1)
	}
	defer lrows.Close()
	fmt.Println("  legs:")
	for lrows.Next() {
		var venue, acct, asset, stype, ss, vm, conf string
		var qty, px any
		var srcTS *time.Time
		var grp, role, key, cclass, psrc, evref *string
		var counted, deployable, hasRecon bool
		if err := lrows.Scan(&venue, &acct, &asset, &qty, &px, &stype, &srcTS,
			&ss, &vm, &conf, &grp, &role, &key, &counted, &cclass,
			&deployable, &psrc, &hasRecon, &evref); err != nil {
			fmt.Fprintln(os.Stderr, "leg scan:", err)
			os.Exit(1)
		}
		ts := "-"
		if srcTS != nil {
			ts = srcTS.UTC().Format(time.RFC3339)
		}
		fmt.Printf("    %s/%s %s qty=%v px=%v type=%s ts=%s scope=%s vm=%s conf=%s grp=%v role=%v key=%v counted=%v dep=%v psrc=%v recon=%v ev=%v\n",
			venue, acct, asset, ratStr(qty), ratStr(px), stype, ts, ss, vm,
			conf, deref(grp), deref(role), deref(key), counted, deployable,
			deref(psrc), hasRecon, deref(evref))
	}
	// baseline 先取——flows 生效窗=(baseline.nav_date, strike.nav_date]
	// 同 B3 对账口径左开右闭。
	var baseNavDate time.Time
	if r.BaselineID != "" {
		if b, berr := perfnav.GetBaseline(ctx, pool, r.BaselineID); berr == nil && b != nil {
			baseNavDate = b.NavDate
			fmt.Printf("  baseline %s kind=%s status=%s capital=%s units=%s npu=%s ev=%s\n",
				b.BaselineID, b.Kind, b.Status, ratStr(b.CapitalBaseUSD),
				ratStr(b.UnitsOutstanding), ratStr(b.NavPerUnit), b.EvidenceRef)
		}
	}
	// flows——生效窗同 B3 口径；无 baseline=全史列示。
	fq := `SELECT flow_ts, flow_type, amount_usd, units_delta,
		dedupe_key, evidence_ref FROM fin_perf_nav_flow
		WHERE nav_date<=$1`
	fargs := []any{r.NavDate.Format("2006-01-02")}
	if !baseNavDate.IsZero() {
		fq += ` AND nav_date>$2`
		fargs = append(fargs, baseNavDate.Format("2006-01-02"))
	}
	fq += ` ORDER BY flow_ts`
	frows, err := pool.Query(ctx, fq, fargs...)
	if err == nil {
		defer frows.Close()
		fmt.Println("  flows:")
		for frows.Next() {
			var fts time.Time
			var ft, dk, ev string
			var amt, ud any
			if frows.Scan(&fts, &ft, &amt, &ud, &dk, &ev) == nil {
				fmt.Printf("    %s %s amt=%v units=%v key=%s ev=%s\n",
					fts.UTC().Format(time.RFC3339), ft, ratStr(amt),
					ratStr(ud), dk, ev)
			}
		}
	}
	arows, err := pool.Query(ctx, `SELECT dim_type, dim_key, wealth_pnl,
		unattributed_residual, owner_intervention, scope_transfer
		FROM fin_perf_nav_attribution WHERE nav_date=$1 ORDER BY dim_type, dim_key`,
		nd.Format("2006-01-02"))
	if err == nil {
		defer arows.Close()
		fmt.Println("  attribution:")
		for arows.Next() {
			var dt, dk string
			var wp, ur, oi, st any
			if arows.Scan(&dt, &dk, &wp, &ur, &oi, &st) == nil {
				fmt.Printf("    %s/%s wealth=%v residual=%v owner_int=%v scope_xfer=%v\n",
					dt, dk, ratStr(wp), ratStr(ur), ratStr(oi), ratStr(st))
			}
		}
	}
}

// cmdReport report 分列——spec§6 六指标+scope 四态计数一行。
func cmdReport(ctx context.Context, pool *pgxpool.Pool, hasDate bool) {
	var nd time.Time
	var q string
	var args []any
	if hasDate {
		var d string
		fmt.Sscan(os.Args[2], &d)
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			fmt.Fprintln(os.Stderr, "date:", err)
			os.Exit(2)
		}
		nd = t
		q = `SELECT nav_date FROM fin_perf_nav_strike WHERE nav_date=$1`
		args = []any{nd.Format("2006-01-02")}
	} else {
		// 无 official 时回退最新任意态——rejected/shadow 行同样
		// 列示（诚实面不空帧）。
		q = `SELECT nav_date FROM fin_perf_nav_strike
			ORDER BY nav_date DESC,
			CASE WHEN state='official' THEN 0 ELSE 1 END LIMIT 1`
	}
	if err := pool.QueryRow(ctx, q, args...).Scan(&nd); err != nil {
		fmt.Fprintln(os.Stderr, "report strike:", err)
		os.Exit(1)
	}
	r, err := perfnav.GetStrike(ctx, pool, nd)
	if err != nil || r == nil {
		fmt.Fprintln(os.Stderr, "GetStrike:", err)
		os.Exit(1)
	}
	// scope 四态计数——input 腿 scope_state 分组。
	var active, retired, excluded, pending int
	_ = pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE scope_state='active'),
		count(*) FILTER (WHERE scope_state='retired'),
		count(*) FILTER (WHERE scope_state='excluded'),
		count(*) FILTER (WHERE scope_state='pending')
		FROM fin_perf_nav_input WHERE nav_date=$1`,
		nd.Format("2006-01-02")).Scan(&active, &retired, &excluded, &pending)
	fmt.Printf("perfnav report nav=%s state=%s\n", nd.Format("2006-01-02"), r.State)
	fmt.Printf("  performance_nav_per_unit=%s\n", ratStr(r.NavPerUnit))
	fmt.Printf("  owner_total=%s\n", ratStr(r.OwnerTotalAssetsUSD))
	fmt.Printf("  managed_deployable=%s\n", ratStr(r.ManagedDeployableCapitalUSD))
	fmt.Printf("  unresolved_valuation=%s\n", ratStr(r.UnresolvedValUSD))
	fmt.Printf("  unresolved_accrued_income=%s items=%v\n",
		ratStr(r.UnresolvedAccruedIncomeUSD), r.UnresolvedAccruedItems)
	fmt.Printf("  capital_scope legs active=%d retired=%d excluded=%d pending=%d\n",
		active, retired, excluded, pending)
	var missN, unresN int
	_ = pool.QueryRow(ctx, `SELECT COALESCE(jsonb_array_length(missing_legs),0),
		COALESCE(jsonb_array_length(unresolved_items),0)
		FROM fin_perf_nav_strike WHERE nav_date=$1`,
		nd.Format("2006-01-02")).Scan(&missN, &unresN)
	fmt.Printf("  missing_legs=%d unresolved_items=%d hash=%s\n",
		missN, unresN, r.InputSnapshotHash)
}

func deref(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}
