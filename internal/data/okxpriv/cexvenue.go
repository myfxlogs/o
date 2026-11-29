package okxpriv

import (
	"context"
	"fmt"

	"o/internal/platform/signutil"
)

// cexvenue.go —— CexVenue 接口缝（O-37450——设计 SSOT
// /opt/o-research/designs/venue-multi-account.md D5「CEX 同形」；
// O-47514 扩面：NeedsPassphrase 凭据族形闸——okx 三件/binance 两件，
// 「形闸按 venue 分件非强三件」spec 钦定）。
// 窄面三职责：verify=验连摘要（SubmitBrokerCred verify-then-write 同源
// 消费——册内 venue fail-closed 不猜端点）；shape=凭据必备件形闸；
// collect=本包 Supervisor roster 迭代私有采集（proto='cex' 活跃户每户
// 一 WS——binance 无 WS 面走 REST 簿记径不入本包）。exec=执行面
// O-37449 落地即兑现（本票立缝不实现——interface 只载已落地面）。
// okx=首实现，币安=第二实现（O-47514 落地）——新所=新 adapter 登记+
// 归族前缀约定，存量户零码。
type CexVenue interface {
	// Name 交易所族名（归族判据——venue token 前缀约定同 venueMatchOKX）。
	Name() string
	// Verify 验连摘要（凭据→venue 只读端实测；err=验连败拒写）。
	Verify(ctx context.Context, creds signutil.Credentials) (string, error)
	// NeedsPassphrase 凭据族形闸——true=api_key/api_secret/passphrase
	// 三件必携（okx）；false=api_key/api_secret 两件（binance 无
	// passphrase 概念——spec 钦定形闸按 venue 分件）。
	NeedsPassphrase() bool
}

// cexAdapter CEX adapter 注册形（verify 由装配层注入——数据域不反向
// 依赖交易域，cmd/core 接 binanceexec/okxexec 实现；nil=未接线
// fail-closed）。
type cexAdapter struct {
	name   string
	pass   bool // NeedsPassphrase——三件/两件凭据族形闸
	verify func(ctx context.Context, creds signutil.Credentials) (string, error)
}

func (a cexAdapter) Name() string          { return a.name }
func (a cexAdapter) NeedsPassphrase() bool { return a.pass }
func (a cexAdapter) Verify(ctx context.Context, creds signutil.Credentials) (string, error) {
	if a.verify == nil {
		return "", fmt.Errorf("cex adapter %s verify 未接线——装配层须 RegisterCexVerify 注入", a.name)
	}
	return a.verify(ctx, creds)
}

// cexVenues venue 族→adapter 注册表（okx/binance 两档——他所进册须先落
// Verify 实现+归族前缀登记，fail-closed 不猜端点同 cexVenueSet 律；
// binance=O-47514 挖矿入金簿记正道 venue 面）。
var cexVenues = []CexVenue{
	cexAdapter{name: "okx", pass: true},
	cexAdapter{name: "binance"},
}

// CexVenueFor venue token→adapter（归族=token 前缀匹配注册表 Name——
// 'okx'/'okx_read'/'okx2' 同族命中 okx adapter；'binance'/'binance2'
// 命中 binance；册外=ok=false 调用方 fail-closed 拒写，同
// SubmitBrokerCred cexVenueSet 闸位）。
func CexVenueFor(venue string) (CexVenue, bool) {
	for _, v := range cexVenues {
		if len(venue) >= len(v.Name()) && venue[:len(v.Name())] == v.Name() {
			return v, true
		}
	}
	return nil, false
}

// RegisterCexVerify 装配层注入 venue 族 verify 实现（cmd/core 接
// okxexec.BalanceEquity/binanceexec.Account——幂等覆写=测试重装配；
// pass 形闸位随原注册项承继不丢——okx 三件/binance 两件不被覆写翻）。
func RegisterCexVerify(name string, fn func(ctx context.Context, creds signutil.Credentials) (string, error)) {
	for i, v := range cexVenues {
		if v.Name() == name {
			cexVenues[i] = cexAdapter{name: name, pass: v.NeedsPassphrase(), verify: fn}
			return
		}
	}
	cexVenues = append(cexVenues, cexAdapter{name: name, verify: fn})
}
