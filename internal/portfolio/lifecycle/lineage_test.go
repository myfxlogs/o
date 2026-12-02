package lifecycle

// lineage_test.go —— O-54617 血缘透传锚：提案携 hypothesis_ref→策略行落值；
// 不携=NULL 合法不拒（史谱不 retrofit 语义）。
import (
	"testing"
)

func TestCommitMintHypothesisLineage(t *testing.T) {
	ctx, r, pool := basisSetup(t)
	mkProposal := func(inst string, hypID *int64) int64 {
		var eid, pid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
			VALUES($1,'funding-hedge','long_perp_short_spot',0.08,'proposed','{}','{}') RETURNING id`, inst).Scan(&eid); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr,hypothesis_ref)
			VALUES($1,$2,'long_perp_short_spot',0.1,$3) RETURNING id`, eid, inst, hypID).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return pid
	}
	hyp := int64(4242)
	pidLinked := mkProposal("LIN-A-USDT", &hyp)
	pidPlain := mkProposal("LIN-B-USDT", nil)

	if _, err := r.commitMint(ctx, admitProp{
		id: pidLinked, inst: "LIN-A-USDT", tmpl: "funding-hedge", dir: "funding_hedge",
		venue: "okx", hypRef: &hyp,
	}, "paper", 50, false, 0, 0, 0); err != nil {
		t.Fatal("携血缘开户:", err)
	}
	var got *int64
	if err := pool.QueryRow(ctx, `SELECT hypothesis_ref FROM fin_strategy WHERE proposal_ref=$1`, pidLinked).
		Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got == nil || *got != 4242 {
		t.Fatalf("血缘应落 4242 got %v", got)
	}

	if _, err := r.commitMint(ctx, admitProp{
		id: pidPlain, inst: "LIN-B-USDT", tmpl: "funding-hedge", dir: "funding_hedge",
		venue: "okx",
	}, "paper", 50, false, 0, 0, 0); err != nil {
		t.Fatal("无血缘开户:", err)
	}
	if err := pool.QueryRow(ctx, `SELECT hypothesis_ref FROM fin_strategy WHERE proposal_ref=$1`, pidPlain).
		Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("不携血缘应 NULL got %v", *got)
	}
}

// admitProposals 扫描面携列实证（p.hypothesis_ref→admitProp→策略行全链）。
func TestAdmitProposalsCarriesHypRef(t *testing.T) {
	ctx, r, pool := basisSetup(t)
	var eid, pid, hid int64
	hid = 777
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('LIN-C-USDT-SWAP','funding-hedge','long_perp_short_spot',0.08,'proposed','{}','{}') RETURNING id`).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr,hypothesis_ref)
		VALUES($1,'LIN-C-USDT-SWAP','long_perp_short_spot',0.1,$2) RETURNING id`, eid, hid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := r.admitProposals(ctx, 50, 0, 0, 0); err != nil {
		t.Fatal("admitProposals:", err)
	}
	var got *int64
	if err := pool.QueryRow(ctx, `SELECT hypothesis_ref FROM fin_strategy WHERE proposal_ref=$1`, pid).
		Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got == nil || *got != 777 {
		t.Fatalf("全链血缘应落 777 got %v", got)
	}
}
