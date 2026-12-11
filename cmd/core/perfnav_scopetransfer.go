package main

// perfnav_scopetransfer.go —— O-100003 增补② scope_transfer 探测器
// v1（CTO 23:51Z 三裁 a 径）：official strike 归因面供数——
// 资本形态迁移（核销/回收/重分类）非 machine edge，须从
// wealth_pnl 残差中单列解释，禁计业绩。
//
// 双面探测（腿侧 USD 量子+bill 侧因果闸）：
//   面A 腿身份跨期计费态翻转——同一 (venue,account,asset,
//     source_type,leg_key) 身份两期 official 间
//     net_counted∧scope_state='active' 计费态翻转→计费集进出
//     值=迁移额（excluded/pending→active=+值入；反向=−值出）。
//   面B 无腿新生源/存量余额腿净流入——63.12 尘埃案型：托管尘
//     本无 leg_key 可翻，恢复=deployable 现金腿净增入计费集。
//     cash:/earn_bal: 族正 delta 合计 − 全族负 delta 合计 −
//     外部注资净额(subscription−redemption)>0 且窗内存在迁移型
//     bill（type∈{1,27,28,75,76,130,131}——划转/convert/理财
//     申赎族，type2/14 交易族不入）→差额=迁移额落 '(ungrouped)'。
//     routine 户间划转腿侧自净（funding−X/trading+X 对消）不产
//     unexplained——bill 闸只证因果不量子，量子=腿侧 USD 残差。
//
// 诚实边界（v1 已知限制，首 official strike 实证迭代）：
//   - bill 闸=窗级存在性非逐资产配对——同窗真外部注资未申报
//     +任意迁移 bill 并发时会被并入 scope_transfer（低估 edge
//     方向=保守，不虚增业绩）；
//   - mt5eq:/pos:/dcd:/earn_*:recon 族不入余额面——MT5 保证金
//     户迁移与衍生品侧资本移动 v1 不捕（XM 走 owner 注资 flow
//     声明面覆盖主径）；
//   - 翻转腿的市值漂移分量不入迁移额（面A只计计费态跃迁值），
//     漂移留 residual 诚实吸收。

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/perfnav"
)

// perfnavLegSnap 单期腿快照——cnt=计费态（net_counted∧
// scope_state='active' 同 strike InScope 判据）；net=资产−
// 负债 USD 值（计费与否无关——面A跃迁取对应侧原值）。
type perfnavLegSnap struct {
	present bool
	cnt     bool
	net     *big.Rat
	grp     string // '(ungrouped)' 归一后桶键
}

// perfnavScopeTransfer 探测器主入口——返回 scope_transfer
// 总额与按 net_group 桶分解（portfolio 行=总额；组行=桶额，
// 保证 Σ行分量与 portfolio 对账一致）。extCapital=窗内
// subscription−redemption 净额（perfnavWriteAttribution 已算）。
func (c coreService) perfnavScopeTransfer(ctx context.Context,
	prevND, curND time.Time, extCapital *big.Rat) (*big.Rat, map[string]*big.Rat, error) {
	legs, err := perfnavLegSnaps(ctx, c.pool,
		prevND.Format("2006-01-02"), curND.Format("2006-01-02"))
	if err != nil {
		return nil, nil, err
	}
	byGroup := map[string]*big.Rat{}
	add := func(grp string, v *big.Rat) {
		if v == nil || v.Sign() == 0 {
			return
		}
		b := byGroup[grp]
		if b == nil {
			b = new(big.Rat)
			byGroup[grp] = b
		}
		b.Add(b, v)
	}

	// 面A——计费态翻转（两期皆在身份集内才判；单侧缺席=面B域）。
	flipped := map[string]bool{}
	for k, p := range legs {
		cur := p.cur
		if !p.prev.present || !cur.present {
			continue
		}
		if p.prev.cnt == cur.cnt {
			continue
		}
		flipped[k] = true
		var amt *big.Rat
		if cur.cnt { // 入计费集——新增计费值=迁移入
			amt = new(big.Rat).Set(cur.net)
		} else { // 出计费集——失去计费值=迁移出（负贡献）
			amt = new(big.Rat).Neg(new(big.Rat).Set(p.prev.net))
		}
		add(cur.grp, amt)
	}

	// 面B——余额族净流入探测（跳过面A翻转身份防双计）。
	posBal := new(big.Rat)
	negOut := new(big.Rat)
	for k, p := range legs {
		if flipped[k] {
			continue
		}
		d := perfnavCntDelta(p)
		if d.Sign() == 0 {
			continue
		}
		if d.Sign() > 0 && perfnavBalanceFamily(k) {
			posBal.Add(posBal, d)
		} else if d.Sign() < 0 {
			negOut.Add(negOut, d)
		}
	}
	unexplained := new(big.Rat).Add(posBal, negOut)
	unexplained.Sub(unexplained, perfnav.RatOrNil(extCapital))
	if unexplained.Sign() > 0 {
		mig, merr := perfnavMigrationBillsExist(ctx, c.pool, prevND, curND)
		if merr != nil {
			return nil, nil, merr
		}
		if mig {
			add("(ungrouped)", unexplained)
		}
	}

	total := new(big.Rat)
	for _, v := range byGroup {
		total.Add(total, v)
	}
	return total, byGroup, nil
}

// perfnavLegPair 单身份两期快照。
type perfnavLegPair struct {
	prev, cur perfnavLegSnap
}

// perfnavCntDelta 计费值变动——cnt=false/缺席侧按 0 计
// （未计费腿不在计费集=其净值对 Δnet 贡献为零）。
func perfnavCntDelta(p perfnavLegPair) *big.Rat {
	cv := func(s perfnavLegSnap) *big.Rat {
		if !s.present || !s.cnt {
			return new(big.Rat)
		}
		return s.net
	}
	return new(big.Rat).Sub(cv(p.cur), cv(p.prev))
}

// perfnavBalanceFamily 余额族腿键——cash:/earn_bal: 前缀
// （leg_key 首段即族——venue 内账户维由 account_id 列承载）。
func perfnavBalanceFamily(key string) bool {
	// key=venue|account|asset|source_type|leg_key 拼接形——
	// leg_key 段取最后 '|‘ 分段。
	if i := strings.LastIndex(key, "|"); i >= 0 {
		key = key[i+1:]
	}
	return strings.HasPrefix(key, "cash:") || strings.HasPrefix(key, "earn_bal:")
}

// perfnavLegSnaps 两期 official 腿快照——身份键=venue|account|
// asset|source_type|leg_key（UNIQUE 约束同组——腿身份全元组）。
func perfnavLegSnaps(ctx context.Context, pool *pgxpool.Pool,
	prevND, curND string) (map[string]perfnavLegPair, error) {
	rows, err := pool.Query(ctx, `SELECT
		venue, account_id, asset, source_type, leg_key,
		nav_date::date::text,
		(net_counted AND scope_state='active'),
		(asset_value_usd - liability_value_usd)::text,
		COALESCE(NULLIF(net_group,''),'(ungrouped)')
		FROM fin_perf_nav_input WHERE nav_date IN ($1,$2)`,
		prevND, curND)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]perfnavLegPair{}
	for rows.Next() {
		var venue, acct, asset, st, lk, nds, netStr, grp string
		var cnt bool
		if rows.Scan(&venue, &acct, &asset, &st, &lk, &nds,
			&cnt, &netStr, &grp) != nil {
			continue
		}
		v, perr := perfnav.ParseRat(netStr)
		if perr != nil || v == nil {
			continue
		}
		key := venue + "|" + acct + "|" + asset + "|" + st + "|" + lk
		p := m[key]
		snap := perfnavLegSnap{present: true, cnt: cnt, net: v, grp: grp}
		if nds == curND {
			p.cur = snap
		} else {
			p.prev = snap
		}
		m[key] = p
	}
	return m, rows.Err()
}

// perfnavMigrationBillsExist 窗内迁移型 bill 存在性闸——type∈
// {1,27,28,75,76,130,131} 划转/convert/理财申赎族（交易族
// type2/14 与 fee 族不入——PnL 不证资本迁移）。窗=(prevND,
// curND] 日界——与腿 Δ 覆盖窗一致。
func perfnavMigrationBillsExist(ctx context.Context, pool *pgxpool.Pool,
	prevND, curND time.Time) (bool, error) {
	var ok bool
	err := pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM fin_venue_bill
		WHERE ts > $1 AND ts <= $2
		  AND type IN ('1','27','28','75','76','130','131'))`,
		prevND, curND).Scan(&ok)
	return ok, err
}
