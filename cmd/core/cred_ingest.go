// cred_ingest.go —— O-60950 前端凭据入仓端点（业主令 2026-12-04④
// 「前端去填写才是对的」——杀文件管道全链：inbox 传文件→scp→docker
// exec stdin→shred 每跳明文窗口+容器可写层建筑陷阱，改 POST 直进内存
// →Seal→upsert→回环自验→审计行，零落盘零日志零回显）。
//
//	POST /cred/ingest  application/json
//	{"venue":"binance","proto":"cex","ticket":"O-60950",
//	 "fields":{"api_key":"…","api_secret":"…","passphrase":"…"}}
//
// 鉴权硬设计（高价值攻击面——匿名可达=闸红不收）：
//
//	· owner bearer token——Authorization: Bearer <token> 必携；
//	  服务端验 sha256(token) 与 app_config `owner.ui_token_sha256`
//	  常数比对（库存哈希非 token 本体——库面泄不泄可用凭据）；
//	  键缺/形坏=503 fail-closed，token 错/缺=401（不区分枚举面）。
//	· 表单率限——per-IP 滑动窗 credIngestPerHour/hour（凭据写=稀有
//	  事件，12/h 对合法绰绰有余对喷写即闸）。
//	· 族写单事务——credput.Ingest×N 同 tx 原子落（半族=形坏凭据
//	  fail-closed 病灶防，同 broker_submit 族原子律）。
//	· 审计行载来源 ip——credput src=http:<ip>（RemoteAddr 实值，
//	  隧道/回环径如实记；凭据值永不入 note/响应/日志）。
//
// 键名推导：venue 形闸（brokerVenueRE 同源）→cred_ns=brokerCredNS
// （roster cred_ns 真源→裸键族首户兼容→venue+'.'+seg 新户），
// app_secrets 键=<cred_ns>.<field>；field 名 ^[a-z][a-z0-9_]{0,31}$。
// 响应只回键名+fp8——值永不回显（请求体进内存即弃，Go string
// GC 托管不可清零=secput 同律最小化已达）。
package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/credput"
)

const (
	credIngestPath    = "/cred/ingest"
	ownerTokenCfgKey  = "owner.ui_token_sha256" // app_config——sha256hex(token)，credentialRE 凭证形自动归 owner 域免册
	credIngestTicket  = "O-60950"               // 审计 ticket=建设票（brokerCredTicket=T-0407 同例）
	credIngestActor   = "dashboard-ui"          // 审计 seat=UI 写族同口径
	credIngestPerHour = 12                      // per-IP 滑动窗上限——凭据写稀有事件帽
)

// credFieldRE 秘件字段名形闸（app_secrets 键尾段——禁点/大写/控制符，
// 命名空间逃逸与怪键形在此绝）。
var credFieldRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// credIngestBody POST /cred/ingest 请求体（fields=名→值映射——值只进
// 内存，响应/日志/审计永不载）。
type credIngestBody struct {
	Venue  string            `json:"venue"`
	Proto  string            `json:"proto"`
	Ticket string            `json:"ticket"`
	Fields map[string]string `json:"fields"`
}

// credRateWin per-IP 滑动窗限流器（单进程内存面——o-core 单实例
// 部署形下够用；重启清零=可接受——写径另有 owner token 硬闸兜底）。
type credRateWin struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (w *credRateWin) allow(ip string, now time.Time, perHour int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.hits == nil {
		w.hits = map[string][]time.Time{}
	}
	cut := now.Add(-time.Hour)
	keep := w.hits[ip][:0]
	for _, t := range w.hits[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) >= perHour {
		w.hits[ip] = keep
		return false
	}
	w.hits[ip] = append(keep, now)
	// 表有界——IP 域实际有限；防万只顺手清空过期 IP 段。
	if len(w.hits) > 4096 {
		for k, v := range w.hits {
			if len(v) == 0 || v[len(v)-1].Before(cut) {
				delete(w.hits, k)
			}
		}
	}
	return true
}

var credIngestWin = &credRateWin{}

// mountCredIngest 凭据入仓端点挂接（同 /inbox HTTP 面——50051 总线）。
func mountCredIngest(mux *http.ServeMux, pool *pgxpool.Pool) {
	mux.HandleFunc("POST "+credIngestPath, credIngestHandler(pool))
}

func credJSON(w http.ResponseWriter, code int, v map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// ownerTokenOK owner bearer 鉴权（sha256 常数比对——token 本体不落
// 库不落日志；键缺/形坏=503 fail-closed 非静默放行）。
func ownerTokenOK(ctx context.Context, pool *pgxpool.Pool, tok string) (bool, error) {
	var raw string
	err := pool.QueryRow(ctx,
		`SELECT value #>> '{}' FROM app_config WHERE key=$1`, ownerTokenCfgKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, errors.New("owner token 未配置——" + ownerTokenCfgKey + " 缺（fail-closed）")
	}
	if err != nil {
		return false, err
	}
	want, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(raw)))
	if err != nil || len(want) != sha256.Size {
		return false, errors.New("owner token 配置形坏——非 sha256hex64（fail-closed）")
	}
	sum := sha256.Sum256([]byte(tok))
	return subtle.ConstantTimeCompare(sum[:], want) == 1, nil
}

// credIngestHandler POST /cred/ingest 全链：鉴权→率限→形闸→cred_ns
// 推导→tx 族写（credput.Ingest×N）→回键名+fp（值永不回）。
func credIngestHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := remoteIP(r)
		// 鉴权先于一切——未认证请求不耗形闸/库面（401 统一面不区分
		// 缺 token/错 token——枚举面零信息）。
		h := r.Header.Get("Authorization")
		tok := ""
		if strings.HasPrefix(h, "Bearer ") {
			tok = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		}
		if tok == "" {
			credJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "err": "owner token 缺——Bearer 必携"})
			return
		}
		ok, err := ownerTokenOK(r.Context(), pool, tok)
		if err != nil {
			credJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "err": "鉴权面不可用"})
			return
		}
		if !ok {
			credJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "err": "owner token 不符"})
			return
		}
		if !credIngestWin.allow(ip, time.Now(), credIngestPerHour) {
			credJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "err": "rate limit——凭据写面每 IP 每小时 12 件帽"})
			return
		}
		// 体帽——秘件族 64KiB/件×8=512KiB 总帽先拒（超限不读全体）。
		r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
		var body credIngestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "JSON 形坏或超限"})
			return
		}
		venue := strings.TrimSpace(body.Venue)
		if !brokerVenueRE.MatchString(venue) {
			credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "venue 形拒——[a-z0-9_-]{1,32}"})
			return
		}
		proto := strings.TrimSpace(body.Proto)
		if proto == "" {
			proto = "cex"
		}
		if proto != "cex" && proto != "cfd" {
			credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "proto 形拒——cex|cfd（cred_ns 推导段）"})
			return
		}
		if len(body.Fields) == 0 || len(body.Fields) > 8 {
			credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "fields 数拒——1..8 件"})
			return
		}
		for name, val := range body.Fields {
			if !credFieldRE.MatchString(name) {
				credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "field 名形拒: " + name})
				return
			}
			if val == "" {
				credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "field 空值拒: " + name})
				return
			}
			if len(val) > credput.MaxPlain {
				credJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "err": "field 超 64KiB 帽: " + name})
				return
			}
		}
		ticket := strings.TrimSpace(body.Ticket)
		if ticket == "" {
			ticket = credIngestTicket
		}
		mk, err := config.ReadMasterKey()
		if err != nil {
			credJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "err": "master key 缺——凭据写径不可用"})
			return
		}
		ctx := r.Context()
		tx, err := pool.Begin(ctx)
		if err != nil {
			credJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "err": "tx: " + err.Error()})
			return
		}
		defer tx.Rollback(ctx)
		credNS, err := brokerCredNS(ctx, tx, venue, proto)
		if err != nil {
			credJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "err": "cred_ns 推导: " + err.Error()})
			return
		}
		// 字段序定死——审计/响应序可对拍（map 序不定不渗漏但乱序难读）。
		names := make([]string, 0, len(body.Fields))
		for n := range body.Fields {
			names = append(names, n)
		}
		sort.Strings(names)
		st := credput.TxStore{T: tx}
		src := "http:" + ip
		keys := make([]string, 0, len(names))
		fps := make([]string, 0, len(names))
		for _, n := range names {
			res, err := credput.Ingest(ctx, st, mk, credput.Spec{
				Key: credNS + "." + n, Plain: body.Fields[n],
				Src: src, Seat: credIngestActor, Ticket: ticket,
			})
			if err != nil {
				credJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "err": "入仓败(已回滚): " + err.Error()})
				return
			}
			keys = append(keys, res.Key)
			fps = append(fps, res.FP)
		}
		if err := tx.Commit(ctx); err != nil {
			credJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "err": "tx commit: " + err.Error()})
			return
		}
		credJSON(w, http.StatusOK, map[string]any{"ok": true, "cred_ns": credNS, "keys": keys, "fps": fps})
	}
}

// remoteIP 来源 ip 实值（RemoteAddr host 段——隧道/回环径如实记；
// X-Forwarded-For 不采信——无可信代理配置面，伪造头不制造假审计源）。
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
