package mdsnap

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

// Member cohort 成员（inst+市场族+24h 计价量+SWAP 面值+raw 集标记）。
type Member struct {
	InstID     string  `json:"inst_id"`
	Mkt        string  `json:"mkt"` // spot|swap
	QuoteVol24 float64 `json:"quote_vol_24h"`
	CtVal      float64 `json:"ct_val"` // SWAP=面值（基础币/张）；SPOT=1
	Raw        bool    `json:"raw"`    // top-N 事件级原始成交集
}

// Cohort T0 cohort 快照（computed_ts+成员榜——证据册/订阅面同读）。
type Cohort struct {
	ComputedTS time.Time          `json:"computed_ts"`
	Source     string             `json:"source"`
	Members    []*Member          `json:"members"`
	ByInst     map[string]*Member `json:"-"`
}

// spotPins 现货钉定标的（spec 钦定 BTC/ETH 现货必覆盖——live 缺席如实记）。
var spotPins = []string{"BTC-USDT", "ETH-USDT"}

// refreshCohort 实证重算 cohort：instruments(SPOT+SWAP live+ctVal)×
// tickers(24h volCcy24h×last=quote 量) → 钉定现货+top20 USDT 永续+
// cohort 内 quote 榜 top10=raw 集。证据落 app_config+ops_event。
func (c *Collector) refreshCohort(ctx context.Context) (*Cohort, error) {
	if c.get == nil {
		return nil, fmt.Errorf("REST 读件未挂")
	}
	insts, err := c.fetchInstruments(ctx)
	if err != nil {
		return nil, err
	}
	ticks, err := c.fetchTickers(ctx)
	if err != nil {
		return nil, err
	}
	co := selectCohort(insts, ticks, c.now().UTC())
	if len(co.Members) == 0 {
		return nil, fmt.Errorf("cohort 空集——目录/行情面病灶 fail-closed")
	}
	c.cohort.Store(co)
	c.persistCohort(ctx, co)
	return co, nil
}

// instRow instruments 归一行（live 判据+ctVal 读件）。
type instRow struct {
	instID string
	mkt    string // spot|swap
	ctVal  float64
	live   bool
}

// tickRow tickers 归一行（24h 计价量原料）。
type tickRow struct {
	volCcy24 float64 // SWAP=基础币量（须×last 折 quote）；SPOT=计价币量直读
	last     float64
}

// fetchInstruments instruments 双族实读（state=live+USDT 键域+ctVal）。
func (c *Collector) fetchInstruments(ctx context.Context) (map[string]instRow, error) {
	out := map[string]instRow{}
	for _, fam := range []struct{ typ, mkt string }{
		{"SPOT", "spot"}, {"SWAP", "swap"},
	} {
		raw, err := c.get(ctx, "/api/v5/public/instruments?instType="+fam.typ)
		if err != nil {
			return nil, fmt.Errorf("instruments %s: %w", fam.typ, err)
		}
		var rows []struct {
			InstID  string `json:"instId"`
			State   string `json:"state"`
			CtVal   string `json:"ctVal"`
			SettleC string `json:"settleCcy"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, fmt.Errorf("instruments %s 解析: %w", fam.typ, err)
		}
		for _, r := range rows {
			if r.State != "live" {
				continue
			}
			if fam.mkt == "spot" {
				if !strings.HasSuffix(r.InstID, "-USDT") {
					continue
				}
			} else {
				if !strings.HasSuffix(r.InstID, "-USDT-SWAP") {
					continue
				}
			}
			ct := 1.0
			if fam.mkt == "swap" {
				var e error
				ct, e = parseF(r.CtVal)
				if e != nil || ct <= 0 {
					continue // 面值缺席=base_sz 折算无源——不入 cohort 如实
				}
			}
			out[r.InstID] = instRow{instID: r.InstID, mkt: fam.mkt, ctVal: ct, live: true}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("instruments live USDT 集零行——目录面病灶")
	}
	return out, nil
}

// fetchTickers tickers 双族 24h 量实读（quote=volCcy24h×last——SWAP
// volCcy24h=基础币量须折；SPOT volCcy24h=计价币量直读同式近似）。
func (c *Collector) fetchTickers(ctx context.Context) (map[string]tickRow, error) {
	out := map[string]tickRow{}
	for _, typ := range []string{"SPOT", "SWAP"} {
		raw, err := c.get(ctx, "/api/v5/market/tickers?instType="+typ)
		if err != nil {
			return nil, fmt.Errorf("tickers %s: %w", typ, err)
		}
		var rows []struct {
			InstID    string `json:"instId"`
			VolCcy24h string `json:"volCcy24h"`
			Last      string `json:"last"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, fmt.Errorf("tickers %s 解析: %w", typ, err)
		}
		for _, r := range rows {
			v, e1 := parseF(r.VolCcy24h)
			l, e2 := parseF(r.Last)
			if e1 != nil || e2 != nil {
				continue // 缺值行不入榜（quote 量不可算=不虚构）
			}
			out[r.InstID] = tickRow{volCcy24: v, last: l}
		}
	}
	return out, nil
}

// selectCohort 纯函数选择面（测试直锤）：钉定现货（live 在册才收——缺席
// 如实缺额不虚构）+SWAP quote24h 榜 top-N+raw=全员榜 top-M。
// quote 口径：SWAP volCcy24h=基础币量×last=USDT 计价量；SPOT
// volCcy24h=计价币（USDT）量直读——两族不同单位不可混算。
func selectCohort(insts map[string]instRow, ticks map[string]tickRow, now time.Time) *Cohort {
	co := &Cohort{ComputedTS: now, Source: "okx instruments live×tickers 24h quote volume", ByInst: map[string]*Member{}}
	quote := func(id string, mkt string) float64 {
		t, ok := ticks[id]
		if !ok {
			return 0
		}
		if mkt == "spot" {
			return t.volCcy24
		}
		return t.volCcy24 * t.last
	}
	// 钉定现货
	for _, pin := range spotPins {
		if _, ok := insts[pin]; !ok {
			continue // 钉定缺席=live 集无此对——如实缺额
		}
		m := &Member{InstID: pin, Mkt: "spot", QuoteVol24: quote(pin, "spot"), CtVal: 1}
		co.Members = append(co.Members, m)
		co.ByInst[pin] = m
	}
	// SWAP 榜 top-N
	var swaps []*Member
	for id, ir := range insts {
		if ir.mkt != "swap" {
			continue
		}
		swaps = append(swaps, &Member{InstID: id, Mkt: "swap", QuoteVol24: quote(id, "swap"), CtVal: ir.ctVal})
	}
	sort.Slice(swaps, func(i, j int) bool { return swaps[i].QuoteVol24 > swaps[j].QuoteVol24 })
	if len(swaps) > cohortPerps {
		swaps = swaps[:cohortPerps]
	}
	for _, m := range swaps {
		co.Members = append(co.Members, m)
		co.ByInst[m.InstID] = m
	}
	// raw 集=全员 quote 榜 top-M（现货+永续同榜——「前 10 高流动标的」；
	// 榜序副本排序不动 Members 原序——册面成员序=spot 钉定在前 swap 榜续）。
	ranked := append([]*Member(nil), co.Members...)
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].QuoteVol24 > ranked[j].QuoteVol24 })
	for i, m := range ranked {
		m.Raw = i < cohortRawTop
	}
	return co
}

// persistCohort 证据双落：app_config(md.t0.cohort JSON 快照——订阅面/
// 研究消费同读册) + ops_event 观测行（成员数/raw 集/榜首——ev=nil 停摆）。
// 双写皆走 ev 池（fin 域正本——app_config bridge 律：fin 写/md 只读
// 副本经 projector 反哺，md 侧直写=副本面违例）。
func (c *Collector) persistCohort(ctx context.Context, co *Cohort) {
	if c.ev == nil {
		c.rej.Inc("cohort_fail")
		log.Printf("[mdsnap] cohort 证据面停摆（ev 池缺——fin 域正本无写径）")
		return
	}
	raw, err := json.Marshal(co)
	if err != nil {
		c.rej.Inc("cohort_fail")
		return
	}
	if _, err := c.ev.Exec(ctx, `INSERT INTO app_config(key,value,updated_by)
		VALUES($1,$2::jsonb,'mdsnap')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now(), updated_by='mdsnap'`,
		cohortKey, string(raw)); err != nil {
		c.rej.Inc("cohort_fail")
		log.Printf("[mdsnap] cohort 证据册写败: %v", err)
		return
	}
	var raws []string
	var nSpot int
	for _, m := range co.Members {
		if m.Raw {
			raws = append(raws, m.InstID)
		}
		if m.Mkt == "spot" {
			nSpot++
		}
	}
	top := ""
	best := -1.0
	for _, m := range co.Members {
		if m.QuoteVol24 > best {
			best, top = m.QuoteVol24, m.InstID
		}
	}
	note := fmt.Sprintf("cohort=%d成员(spot钉%d+swap榜%d) raw事件级=%d[%s] 榜首=%s quote24h榜口径=volCcy24h×last",
		len(co.Members), nSpot, len(co.Members)-nSpot, len(raws),
		strings.Join(raws, ","), top)
	if _, err := c.ev.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,$2,$3,$4)`,
		seat, eventObs, ticket, note); err != nil {
		c.rej.Inc("cohort_fail")
	}
}

// cohortLoop 周期刷新（首载同步做——Run 前 cohort 空集拨号环自会等待；
// 刷新变更经 cohortCh 通知拨号环换面）。
func (c *Collector) cohortLoop(ctx context.Context, errc chan<- error) {
	if _, err := c.refreshCohort(ctx); err != nil {
		c.rej.Inc("cohort_fail")
		log.Printf("[mdsnap] cohort 首载败: %v——拨号环等待重试", err)
	}
	t := time.NewTicker(cohortTTL) // sched-exempt-ok：cohort 目录/榜重算拍（6h 低频非业务轮询）
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			old := fingerprint(c.memberSet())
			co, err := c.refreshCohort(ctx)
			if err != nil {
				c.rej.Inc("cohort_fail")
				log.Printf("[mdsnap] cohort 刷新败（旧集照跑）: %v", err)
				continue
			}
			if fingerprint(co.ByInst) != old {
				log.Printf("[mdsnap] cohort 变更——拨号环指纹比对换订阅面")
			}
		}
	}
}

// fingerprint 订阅面指纹（成员集+raw 集——变更=订阅面该换）。
func fingerprint(ms map[string]*Member) string {
	if len(ms) == 0 {
		return ""
	}
	ids := make([]string, 0, len(ms))
	for id, m := range ms {
		mark := "a"
		if m.Raw {
			mark = "r"
		}
		ids = append(ids, id+":"+mark)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}
