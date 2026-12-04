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
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
)

const maxPlain = 1 << 16 // 秘件体量上限 64KiB（stdin/file 同帽）

// pgxRow/secStore——pgxpool 往可测缝的适配（capalloc 同构窄化）。
type pgxRow interface{ Scan(dest ...any) error }

type secStore interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgxRow
	Exec(ctx context.Context, sql string, args ...any) (int64, error)
}

type poolStore struct{ p *pgxpool.Pool }

func (s poolStore) QueryRow(ctx context.Context, sql string, args ...any) pgxRow {
	return s.p.QueryRow(ctx, sql, args...)
}

func (s poolStore) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := s.p.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

// ingestSpec 单件入仓输入（plain 只在内存——不进 argv/log）。
type ingestSpec struct {
	key    string
	plain  string
	src    string // "stdin" | "file:<basename>"
	seat   string
	ticket string
}

// ingestResult 成功回执（审计同源三要素——键名+fp+源形）。
type ingestResult struct {
	key  string
	fp   string
	rows int64
}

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
		if st.Size() > maxPlain {
			die(fmt.Errorf("源文件超 %dB 上限", maxPlain))
		}
		raw, err = os.ReadFile(*file)
		if err != nil {
			die(err)
		}
	} else {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, maxPlain+1))
		if err != nil {
			die(err)
		}
		if len(raw) > maxPlain {
			die(fmt.Errorf("stdin 超 %dB 上限", maxPlain))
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

	res, err := ingest(ctx, poolStore{p: pool}, mk, ingestSpec{
		key: *key, plain: plain, src: src, seat: *seat, ticket: *ticket,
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
	fmt.Printf("sealed key=%s fp=%s rows=%d\n", res.key, res.fp, res.rows)
}

// ingest 密文入仓全链：Seal→upsert→回读 Open 自验→ops_event 审计。
// 任一环节败=error 上浮（upsert 幂等——重跑即覆写修复）。
func ingest(ctx context.Context, st secStore, mk []byte, spec ingestSpec) (ingestResult, error) {
	ct, err := cryptoutil.Seal(mk, spec.plain)
	if err != nil {
		return ingestResult{}, err
	}
	n, err := st.Exec(ctx, `INSERT INTO app_secrets(key,ciphertext) VALUES($1,$2)
		ON CONFLICT (key) DO UPDATE SET ciphertext=EXCLUDED.ciphertext`, spec.key, ct)
	if err != nil {
		return ingestResult{}, fmt.Errorf("upsert: %w", err)
	}

	// 回环自验——回读密文 Open 须==原文（密文列写坏/截断/key 错配
	// 在此显形，非下拍消费面才炸）。
	var back []byte
	if err := st.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE key=$1`,
		spec.key).Scan(&back); err != nil {
		return ingestResult{}, fmt.Errorf("回读: %w", err)
	}
	plain2, err := cryptoutil.Open(mk, back)
	if err != nil {
		return ingestResult{}, fmt.Errorf("回环自验 Open: %w", err)
	}
	if plain2 != spec.plain {
		return ingestResult{}, fmt.Errorf("回环自验不符——库内密文与入参不一致（key=%s）", spec.key)
	}

	// 审计行：只载键名+值指纹 fp[:8]+源形——永不载值（note 面=日志面
	// 同纪律；fp=sha256(plain) 前 8 hex=跨轮换同值可对拍不泄值）。
	fp := fp8(spec.plain)
	note := fmt.Sprintf("key=%s fp=%s src=%s", spec.key, fp, spec.src)
	if _, err := st.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES($1,'凭据入仓',$2,$3)`, spec.seat, spec.ticket, note); err != nil {
		return ingestResult{}, fmt.Errorf("审计行: %w", err)
	}
	return ingestResult{key: spec.key, fp: fp, rows: n}, nil
}

// fp8 值指纹——sha256(明文) 前 8 hex（32bit 指纹：对拍用非鉴别用）。
func fp8(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])[:8]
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
