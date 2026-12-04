// bnverify —— binance 只读账户面一发验证（O-60890 激活序③验收件，
// okxverify 同族收窄版）：roster cred_ns→app_secrets 密文列解封→
// APIPermissions+Account+DCIAccounts 三拉只读，打印非密摘要
// （权限布尔/资产计数/DCI 行数）——零密钥零金额零明文回显。
// 用法：bnverify [-venue binance]（容器内径：docker exec o-core
// /bin/bnverify；DSN 取 env DB_DSN，master key 取 env O_MASTER_KEY_FILE
// 缺省 /run/secrets/o_master_key）。只读面——无任何 mutating 调用。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/platform/signutil"
	"o/internal/trading/binanceexec"
)

func main() {
	venue := flag.String("venue", "binance", "fin_venue_roster venue 键")
	flag.Parse()
	ctx := context.Background()

	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		die(errors.New("DB_DSN 缺（容器内 env 应自带）"))
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		die(err)
	}
	defer pool.Close()

	creds, err := credsFor(ctx, pool, *venue)
	if err != nil {
		die(err)
	}
	cli := binanceexec.NewClient(creds)

	// ① apiRestrictions 权限九宫格（修法0 探针同件）。
	perm, err := cli.APIPermissions(ctx)
	if err != nil {
		die(fmt.Errorf("apiRestrictions: %w", err))
	}
	fmt.Printf("apiRestrictions spotMargin=%v withdrawals=%v universalTransfer=%v ipRestrict=%v\n",
		perm["enableSpotAndMarginTrading"], perm["enableWithdrawals"],
		perm["permitsUniversalTransfer"], perm["ipRestrict"])

	// ② /api/v3/account 现货余额面（只读——资产名+非零计数，金额不回显）。
	acct, err := cli.Account(ctx)
	if err != nil {
		die(fmt.Errorf("account: %w", err))
	}
	nz := []string{}
	for a, v := range acct {
		if v != 0 {
			nz = append(nz, a)
		}
	}
	sort.Strings(nz)
	fmt.Printf("account assets=%d nonzero=%d [%v]\n", len(acct), len(nz), nz)

	// ③ DCI accounts 开户态（SAPI 只读——行数+enablePurchase 计数）。
	rows, err := cli.DCIAccounts(ctx)
	if err != nil {
		die(fmt.Errorf("dci accounts: %w", err))
	}
	pur := 0
	for _, r := range rows {
		if v, _ := r["enablePurchase"].(bool); v {
			pur++
		}
	}
	fmt.Printf("dci accounts rows=%d enablePurchase=%d\n", len(rows), pur)
}

// credsFor roster cred_ns→app_secrets 两键解封（binanceCreds 同径同键形
// ——cred_ns.api_key/api_secret；行缺/解封败=err 显形）。
func credsFor(ctx context.Context, pool *pgxpool.Pool, venue string) (signutil.Credentials, error) {
	var ns string
	err := pool.QueryRow(ctx, `SELECT cred_ns FROM fin_venue_roster
		WHERE venue=$1 AND proto='cex' AND state NOT IN ('disabled','removed')`,
		venue).Scan(&ns)
	if errors.Is(err, pgx.ErrNoRows) {
		return signutil.Credentials{}, fmt.Errorf("venue %s roster 无 cex 在册户", venue)
	}
	if err != nil {
		return signutil.Credentials{}, err
	}
	mk, err := config.ReadMasterKey()
	if err != nil {
		return signutil.Credentials{}, fmt.Errorf("master key: %w", err)
	}
	var creds signutil.Credentials
	for _, suf := range []string{"api_key", "api_secret"} {
		var ct []byte
		if err := pool.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE key=$1`,
			ns+"."+suf).Scan(&ct); err != nil {
			return signutil.Credentials{}, fmt.Errorf("%s.%s 读: %w", ns, suf, err)
		}
		plain, err := cryptoutil.Open(mk, ct)
		if err != nil {
			return signutil.Credentials{}, fmt.Errorf("%s.%s 解封: %w", ns, suf, err)
		}
		if suf == "api_key" {
			creds.Key = plain
		} else {
			creds.Secret = plain
		}
	}
	return creds, nil
}

func die(e error) { fmt.Fprintln(os.Stderr, e); os.Exit(1) }
