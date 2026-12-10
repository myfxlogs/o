// capscope —— 资本范围册操作员窄入口（O-100001 spec②）：fin_capital_
// scope 退役唯一生产写径——Retire 单事务（scope→retired 三 include
// false+末活口 venue roster disabled+ops_event 审计行同事务）。
// 等效授权闸=actor/evidence/ticket/note 四参强制全携（无证据不退役）；
// fin_account operational 关闭不在本件——归 SetAccountState 显式
// 账户生命周期径（disabled 前置+零引用核销+墓碑）。
//
// 用法：
//
//	FIN_PG_DSN=… capscope retire -scope exness:3001157 -actor <席> \
//	  -evidence "<取证锚>" -ticket O-100001 -note "残余权益待处理——…"
//	FIN_PG_DSN=… capscope snapshot   # 四态快照只读 dump
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/capscope"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: capscope <retire|snapshot> [flags]")
		os.Exit(2)
	}
	op := os.Args[1]
	fs := flag.NewFlagSet(op, flag.ExitOnError)
	scope := fs.String("scope", "", "scope_id（retire 必填）")
	actor := fs.String("actor", "", "操作席（retire 必填）")
	evidence := fs.String("evidence", "", "取证锚（retire 必填——无证据不退役）")
	ticket := fs.String("ticket", "", "归属票号（retire 必填——审计行出处）")
	note := fs.String("note", "", "残余权益/凭据/历史处置交代（retire 必填）")
	fs.Parse(os.Args[2:])

	dsn := os.Getenv("FIN_PG_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "FIN_PG_DSN 缺——钱径池不可达 fail-closed")
		os.Exit(2)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "capscope: 池建败: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	ctx := context.Background()

	switch op {
	case "retire":
		if *scope == "" || *actor == "" || *evidence == "" || *ticket == "" || *note == "" {
			fmt.Fprintln(os.Stderr, "用法: capscope retire -scope S -actor A -evidence E -ticket T -note N（五参全必携）")
			os.Exit(2)
		}
		res, err := capscope.Retire(ctx, pool, *scope, *actor, *evidence, *ticket, *note)
		if err != nil {
			fmt.Fprintf(os.Stderr, "capscope retire: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("scope=%s 已退役（roster_off=%v audit#%d——ops_event 同事务已落）\n",
			res.ScopeID, res.RosterOff, res.AuditID)
	case "snapshot":
		snap, err := capscope.Snapshot(ctx, pool)
		if err != nil {
			fmt.Fprintf(os.Stderr, "capscope snapshot: %v\n", err)
			os.Exit(1)
		}
		b, _ := json.MarshalIndent(snap, "", "  ")
		fmt.Println(string(b))
	default:
		fmt.Fprintf(os.Stderr, "未知 op %q——只认 retire|snapshot\n", op)
		os.Exit(2)
	}
}
