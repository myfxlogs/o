package dcdexec

import (
	"strings"
	"testing"
)

// O-99830 CTO 02:38 裁定②锚：exec.open_freeze 模板冻结闸在
// dcdexec.Open 生效（tier2 DCD 开仓径同覆盖——earn_tier2 装配缝
// 复用本函数）；命中=exec_open_freeze 拒开且 venue 零调用；
// 名单缺席/他模板=不冻放行下游径。
func TestDcdExecOpenFreezeGate(t *testing.T) {
	ctx, pool := redeemFixture(t)
	v := &stubVenue{avail: 1e9}

	// 案①名单含 dcd_call——命中拒开（venue stub 零调用=闸在最顶）。
	// 名单形=逗号分隔字符串（DMSet 标量闸拒 jsonb 数组——CTO 03:08
	// 实证；多值逗号+空白形同锚）。
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('exec.open_freeze','" other_x , dcd_call "'::jsonb)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, redeemDeps(t, pool, nil), v, redeemSpec()); err == nil ||
		!strings.Contains(err.Error(), "exec_open_freeze") {
		t.Fatalf("冻结名单命中应拒开: %v", err)
	}
	if v.tradeCalls != 0 || len(v.quoteSz) != 0 {
		t.Fatalf("冻结拒开 venue 不应被调用: trade=%d quote=%d",
			v.tradeCalls, len(v.quoteSz))
	}
	// 案②同名单他模板 dcd_put——不冻放行下游（err 不含冻结词）。
	spec := redeemSpec()
	spec.Template = "dcd_put"
	if _, err := Open(ctx, redeemDeps(t, pool, nil), v, spec); err != nil &&
		strings.Contains(err.Error(), "exec_open_freeze") {
		t.Fatalf("他模板不应被冻结闸拦: %v", err)
	}
	// 案③名单摘除=不冻（键缺 fail-open——下游径错误非冻结词）。
	if _, err := pool.Exec(ctx, `DELETE FROM app_config WHERE key='exec.open_freeze'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, redeemDeps(t, pool, nil), v, redeemSpec()); err != nil &&
		strings.Contains(err.Error(), "exec_open_freeze") {
		t.Fatalf("键缺席不应冻结: %v", err)
	}
}

// 案④数组形宽容读锚——直插 SQL 写 jsonb 数组（非 dmconfig 径）
// 不炸照拒（ParseStringList 双形：数组=宽容读面，字符串=dmconfig
// 唯一可写形——CTO 03:08 阻断返修钉死）。
func TestDcdExecOpenFreezeArrayTolerant(t *testing.T) {
	ctx, pool := redeemFixture(t)
	v := &stubVenue{avail: 1e9}
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('exec.open_freeze','["dcd_call"]'::jsonb)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, redeemDeps(t, pool, nil), v, redeemSpec()); err == nil ||
		!strings.Contains(err.Error(), "exec_open_freeze") {
		t.Fatalf("数组形宽容读应同拒: %v", err)
	}
}
