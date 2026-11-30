// swapkey.go —— md_signal kind='mt5_swap' 键解析（工单#49278）：写径
// fin_0257/O-37448 户命名空间——exness 兼容锚=裸 sym 存量键，他户
// venue:sym 前缀（xmglobal:BTCUSD# 在案）。消费侧多持裸 sym
// （bridge.xvenue.map 值/注册表 symbol 域）——key=$1 直查必 miss。
// 解析=双形匹配单实现（禁各处平行第二套）：裸键精确优先（exness
// 存量语义不动），否则右段全键（right() 定长比对——LIKE 万能符
// 注入面零）；多 venue 同名符时序新者决胜（确定序防任意行）。
// 返 ""+ErrNoRows=无命中——调用方按缺席如实径（fail-closed 不虚构）。
package mt5

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SwapKey 裸 sym→mt5_swap 实键。sym 已是全键（含 ':'）时精确命中
// 直返——影子臂 catalog 键域同径兼容。
func SwapKey(ctx context.Context, pool *pgxpool.Pool, sym string) (string, error) {
	var k string
	err := pool.QueryRow(ctx, `SELECT key FROM md_signal
		WHERE kind='mt5_swap' AND (key=$1 OR right(key, length($1)+1) = ':'||$1)
		ORDER BY (key=$1) DESC, ts DESC LIMIT 1`, sym).Scan(&k)
	if err != nil {
		return "", err // pgx.ErrNoRows=无命中——缺席如实
	}
	return k, nil
}

// SwapKeyOK SwapKey 便利壳：命中返键，未命中/读败返 ok=false（调用方
// 缺席径统一——pgx.ErrNoRows 与真错同归缺席，区分留给需要观测的面）。
func SwapKeyOK(ctx context.Context, pool *pgxpool.Pool, sym string) (string, bool) {
	k, err := SwapKey(ctx, pool, sym)
	if err != nil || k == "" {
		return "", false
	}
	return k, true
}
