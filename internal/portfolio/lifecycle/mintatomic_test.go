package lifecycle

// mintatomic_test.go —— O-99910 commitMint 开户三写原子性锚：
// fin_strategy+fin_strategy_transition+fin_proposal armed 同事务——
// transition 写败注入下不得留半开户孤儿行（策略行已插+提案未 armed
// 的撕裂态=审计#91462 病灶形）。
import (
	"context"
	"testing"
)

func TestCommitMintAtomicRollback(t *testing.T) {
	ctx, r, pool := basisSetup(t)

	var eid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('MINT-ATOMIC-USDT','funding-hedge','long_perp_short_spot',0.08,'proposed','{}','{}') RETURNING id`).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,'MINT-ATOMIC-USDT','long_perp_short_spot',0.1) RETURNING id`, eid).Scan(&pid); err != nil {
		t.Fatal(err)
	}

	// 故障注入：transition 写径触发器强制抛错（测后即拆——testdb 专用面）。
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION mintatomic_fail() RETURNS trigger AS $f$
		BEGIN RAISE EXCEPTION 'mintatomic injected failure'; END; $f$ LANGUAGE plpgsql`); err != nil {
		t.Fatal("注入函数建败:", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER mintatomic_fail_trg BEFORE INSERT ON fin_strategy_transition
		FOR EACH ROW EXECUTE FUNCTION mintatomic_fail()`); err != nil {
		t.Fatal("注入触发器建败:", err)
	}
	defer func() {
		pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS mintatomic_fail_trg ON fin_strategy_transition`)
		pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS mintatomic_fail()`)
	}()

	if _, err := r.commitMint(ctx, admitProp{
		id: pid, inst: "MINT-ATOMIC-USDT", tmpl: "funding-hedge", dir: "funding_hedge",
		venue: "okx",
	}, "paper", 50, false, 0, 0, 0); err == nil {
		t.Fatal("transition 写败应冒泡错误")
	}

	// 原子性断言：fin_strategy 零残留+提案未 armed=无半开户。
	var nstrat, ntrans int
	var pstate string
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy WHERE proposal_ref=$1`, pid).Scan(&nstrat); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy_transition tr
		JOIN fin_strategy s ON s.id=tr.strategy_id WHERE s.proposal_ref=$1`, pid).Scan(&ntrans); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_proposal WHERE id=$1`, pid).Scan(&pstate); err != nil {
		t.Fatal(err)
	}
	if nstrat != 0 || ntrans != 0 {
		t.Fatalf("回滚后应零残留: strategy=%d transition=%d", nstrat, ntrans)
	}
	if pstate == "fin_armed" {
		t.Fatalf("提案不应 armed（开户未成）: state=%s", pstate)
	}
}
