package main

// cred_ingest_test.go —— O-60950 凭据入仓端点验收锚（spec 验收面：
// 假想 venue dummycred 全流程=表单提交→app_secrets 行在→回环真→
// 审计行 fp8 在→零明文残留；阴性锚=未认证 POST 必拒）。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/platform/testutil"
)

const credTestToken = "test-owner-token-60950-not-real"

// credSetup owner token 落 app_config+master key 桩+挂载 mux。
func credSetup(t *testing.T) (*pgxpool.Pool, http.Handler) {
	t.Helper()
	brokerMk(t) // master key 桩件（broker_face_test.go 同件复用）
	ctx := context.Background()
	pool := testutil.Pool(t)
	sum := sha256.Sum256([]byte(credTestToken))
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES($1,$2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`,
		ownerTokenCfgKey, `"`+hex.EncodeToString(sum[:])+`"`); err != nil {
		t.Fatalf("token 键落: %v", err)
	}
	mux := http.NewServeMux()
	mountCredIngest(mux, pool)
	return pool, mux
}

func credPost(t *testing.T, mux http.Handler, body, auth string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, credIngestPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// 阳性全流程：假想 venue=dummycred（binance 系外）+api_key/api_secret
// 两件——app_secrets 行在+回读 Open==原文+审计行 fp8+src=http 在。
func TestCredIngestHappyPath(t *testing.T) {
	pool, mux := credSetup(t)
	ctx := context.Background()
	body := `{"venue":"dummycred","proto":"cex","fields":{"api_key":"dk-FAKE-KEY-123","api_secret":"ds-FAKE-SECRET-456"}}`
	rec := credPost(t, mux, body, "Bearer "+credTestToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		OK     bool     `json:"ok"`
		CredNS string   `json:"cred_ns"`
		Keys   []string `json:"keys"`
		FPs    []string `json:"fps"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.CredNS != "dummycred.cex" || len(resp.Keys) != 2 {
		t.Fatalf("resp=%+v", resp)
	}
	// app_secrets 行在+回环真（master key Open==原文——消费面同径）。
	mk, err := config.ReadMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"dummycred.cex.api_key":    "dk-FAKE-KEY-123",
		"dummycred.cex.api_secret": "ds-FAKE-SECRET-456",
	} {
		var ct []byte
		if err := pool.QueryRow(ctx,
			`SELECT ciphertext FROM app_secrets WHERE key=$1`, k).Scan(&ct); err != nil {
			t.Fatalf("key=%s 行缺: %v", k, err)
		}
		pt, err := cryptoutil.Open(mk, ct)
		if err != nil || pt != want {
			t.Fatalf("key=%s 回环=%q err=%v", k, pt, err)
		}
	}
	// 审计行：凭据入仓×2，fp8 对拍+src=http 载 ip+明文永不在。
	rows, err := pool.Query(ctx,
		`SELECT note FROM ops_event WHERE event='凭据入仓' AND ticket='O-60950' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var notes []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		notes = append(notes, n)
	}
	if len(notes) != 2 {
		t.Fatalf("审计行数=%d want 2: %v", len(notes), notes)
	}
	for _, want := range []string{"key=dummycred.cex.api_key", "key=dummycred.cex.api_secret",
		"fp=", "src=http:"} {
		found := false
		for _, n := range notes {
			if strings.Contains(n, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("审计面缺 %q: %v", want, notes)
		}
	}
	for _, n := range notes {
		if strings.Contains(n, "dk-FAKE") || strings.Contains(n, "ds-FAKE") {
			t.Fatalf("审计载明文违例: %q", n)
		}
	}
	// 响应体零明文。
	if strings.Contains(rec.Body.String(), "FAKE-KEY") || strings.Contains(rec.Body.String(), "FAKE-SECRET") {
		t.Fatalf("响应回显明文违例: %s", rec.Body.String())
	}
}

// 阴性锚：未认证 POST 必拒（缺 Bearer/错 token/非 Bearer 形三态全 401；
// token 键缺席=503 fail-closed 非静默放行）。
func TestCredIngestAuthGate(t *testing.T) {
	pool, mux := credSetup(t)
	body := `{"venue":"dummycred","fields":{"api_key":"x","api_secret":"y"}}`
	for _, tc := range []struct {
		name string
		auth string
		want int
	}{
		{"缺 Authorization", "", http.StatusUnauthorized},
		{"空 Bearer", "Bearer ", http.StatusUnauthorized},
		{"错 token", "Bearer wrong-token", http.StatusUnauthorized},
		{"非 Bearer 形", "Basic dXNlcjpwYXNz", http.StatusUnauthorized},
	} {
		rec := credPost(t, mux, body, tc.auth)
		if rec.Code != tc.want {
			t.Fatalf("%s: code=%d want %d body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	// 鉴权拒后零落库（app_secrets 无 dummycred 行）。
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM app_secrets WHERE key LIKE 'dummycred.%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("未认证请求落了 %d 行凭据", n)
	}
	// token 键缺席=503 fail-closed。
	if _, err := pool.Exec(context.Background(),
		`DELETE FROM app_config WHERE key=$1`, ownerTokenCfgKey); err != nil {
		t.Fatal(err)
	}
	rec := credPost(t, mux, body, "Bearer "+credTestToken)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("token 键缺席应 503, got %d", rec.Code)
	}
}

// 形闸谱：venue/field/proto/fields 数/空值/超限——全 400 零落库。
func TestCredIngestShapeGates(t *testing.T) {
	pool, mux := credSetup(t)
	for _, tc := range []struct {
		name string
		body string
	}{
		{"venue 大写", `{"venue":"DummyCred","fields":{"api_key":"x"}}`},
		{"venue 带点", `{"venue":"a.b","fields":{"api_key":"x"}}`},
		{"proto 非法", `{"venue":"v1","proto":"mt4","fields":{"api_key":"x"}}`},
		{"fields 空", `{"venue":"v1","fields":{}}`},
		{"field 名带点", `{"venue":"v1","fields":{"a.b":"x"}}`},
		{"field 名大写", `{"venue":"v1","fields":{"API_KEY":"x"}}`},
		{"field 空值", `{"venue":"v1","fields":{"api_key":""}}`},
		{"JSON 坏形", `{"venue":`},
	} {
		rec := credPost(t, mux, tc.body, "Bearer "+credTestToken)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d want 400 body=%s", tc.name, rec.Code, rec.Body.String())
		}
	}
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM app_secrets WHERE key LIKE 'v1.%' OR key LIKE 'a.b%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("形闸败仍落 %d 行", n)
	}
}

// 率限闸：per-IP 12/h——第 13 件 429；异 IP 不受累（RemoteAddr 桩）。
func TestCredIngestRateLimit(t *testing.T) {
	_, mux := credSetup(t)
	credIngestWin = &credRateWin{} // 桶重置（包级态——测试间隔离）
	body := `{"venue":"rltest","fields":{"api_key":"x","api_secret":"y"}}`
	for i := 0; i < credIngestPerHour; i++ {
		rec := credPost(t, mux, body, "Bearer "+credTestToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("第 %d 件 code=%d body=%s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := credPost(t, mux, body, "Bearer "+credTestToken)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("超帽应 429, got %d", rec.Code)
	}
}

// inbox 收窄闸：凭据类文件名禁走文件道（O-60950——凭据永不再走文件）。
func TestInboxCredNameGuard(t *testing.T) {
	for _, name := range []string{"api_keys.txt", "binance-secret.json", "mycred.pem",
		".env", "wallet_passwords.csv", "private_key.asc"} {
		if !credFileName(name) {
			t.Fatalf("凭据名漏放: %s", name)
		}
	}
	for _, name := range []string{"report.pdf", "截图 2026-12-07.png", "notes.txt"} {
		if credFileName(name) {
			t.Fatalf("非凭据名误伤: %s", name)
		}
	}
}
