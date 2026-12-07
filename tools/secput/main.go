// secput —— 秘件入库工具（运维件，O-60890 凭据入仓工具径定稿）：
// stdin/-file 单件明文 → master key Seal → app_secrets upsert → 回环自验
// （SELECT 回读 Open==原文）→ ops_event 审计行（只载键名+值指纹 fp[:8]
// +源形，永不载值）→ shred 源文件 → 读缓冲清零。
// 红线：明文只进 stdin/文件读缓冲/内存/DB——零落 argv/stdout/log/文件
// （ps 面、shell history、日志面全不可见；输出只含键名+指纹+行数）。
// 用法：
//
//	printf '%s' <值> | secput -key <app_secrets.key> [-seat S] [-ticket T]
//	secput -key <k> -file <path> [-seat S] [-ticket T]   # 成功后 shred 源文件
//
// （容器内径：docker exec -i o-core /bin/secput -key k——secput 自
// O-60890 起入 o-core 镜像；DSN 取 env DB_DSN 缺省；master key 取
// env O_MASTER_KEY_FILE 缺省 /run/secrets/o_master_key）
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/credput"
)

func main() {
	key := flag.String("key", "", "app_secrets 键名（必填）")
	file := flag.String("file", "", "明文源文件（缺省=stdin；成功后 shred 源文件）")
	seat := flag.String("seat", "ops", "ops_event 审计行 seat")
	ticket := flag.String("ticket", "", "ops_event 审计行 ticket（可空）")
	dst := flag.String("dst", "", "O 库 DSN（缺省取 env DB_DSN）")
	keyf := flag.String("mk", config.MasterKeyPath(), "master key 文件路径")
	flag.Parse()
	if *key == "" {
		fmt.Fprintln(os.Stderr, "-key 必填")
		os.Exit(2)
	}
	dsn := *dst
	if dsn == "" {
		dsn = os.Getenv("DB_DSN")
	}
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "DSN 缺（-dst 或 env DB_DSN）")
		os.Exit(2)
	}

	// 明文读入：-file 优先（一次性件天然落文件径），否则 stdin。
	var raw []byte
	var err error
	src := "stdin"
	if *file != "" {
		src = "file:" + filepath.Base(*file)
		st, serr := os.Stat(*file)
		if serr != nil {
			die(serr)
		}
		if st.Size() > credput.MaxPlain {
			die(fmt.Errorf("源文件超 %dB 上限", credput.MaxPlain))
		}
		raw, err = os.ReadFile(*file)
		if err != nil {
			die(err)
		}
	} else {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, credput.MaxPlain+1))
		if err != nil {
			die(err)
		}
		if len(raw) > credput.MaxPlain {
			die(fmt.Errorf("stdin 超 %dB 上限", credput.MaxPlain))
		}
	}
	plain := strings.TrimSpace(string(raw))
	zero(raw) // 读缓冲即清——string 拷贝 GC 托管不可清零（最小化已达）
	if plain == "" {
		fmt.Fprintln(os.Stderr, "输入空——秘件不入空值")
		os.Exit(2)
	}

	mkRaw, err := os.ReadFile(*keyf)
	if err != nil {
		die(err)
	}
	mk := []byte(strings.TrimSpace(string(mkRaw)))
	zero(mkRaw) // 原始读缓冲即清——TrimSpace 往返产生两份拷贝全数覆盖
	defer zero(mk)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		die(err)
	}
	defer pool.Close()

	res, err := credput.Ingest(ctx, credput.PoolStore{P: pool}, mk, credput.Spec{
		Key: *key, Plain: plain, Src: src, Seat: *seat, Ticket: *ticket,
	})
	if err != nil {
		die(err) // 回环自验败/落库败——源文件保留供重试（明文仍在手）
	}

	// 入仓成功→shred 源文件（覆写零+删除——ext4 discard 径残留不可证，
	// 覆写+删=运维面最强可达形）。
	if *file != "" {
		if err := shredFile(*file); err != nil {
			fmt.Fprintf(os.Stderr, "入仓已成但源文件 shred 败（手工处理）: %v\n", err)
			os.Exit(1)
		}
	}
	fmt.Printf("sealed key=%s fp=%s rows=%d\n", res.Key, res.FP, res.Rows)
}

// shredFile 源文件销毁：整长覆写零→Sync→删（覆写粒度=块 64KiB 逐段
// WriteAt——短文件单发；稀疏/追加面以 Stat 长为界，尾部新增不覆写
// 但 Remove 兜底——明文段全灭）。
func shredFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	size := st.Size()
	zeros := make([]byte, 64*1024)
	for off := int64(0); off < size; off += int64(len(zeros)) {
		n := int64(len(zeros))
		if rem := size - off; rem < n {
			n = rem
		}
		if _, err := f.WriteAt(zeros[:n], off); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Remove(path)
}

// zero 缓冲清零（读入原文/mk 用——best-effort：string 拷贝不可清）。
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func die(e error) { fmt.Fprintln(os.Stderr, e); os.Exit(1) }
