package newsguard

import (
	"encoding/xml"
	"testing"
	"time"
)

// 黑名单词表判定面——黑天鹅级命中/行情波动词不命中（误报率核心质量账）。
func TestFamilyOf(t *testing.T) {
	hit := map[string]string{
		"Ethena's USDe stablecoin depegs to $0.93 amid redemption spiral":      "depeg",
		"USDe depeg triggers $35M in liquidations across lending markets":      "depeg",
		"Major exchange exploited for $100M in hot wallet breach":              "exploit",
		"Bridge hack drains $50M from protocol treasury":                       "exploit",
		"Binance halts USDT withdrawals amid liquidity concerns":               "halt",
		"OKX suspends trading for token after security review":                 "halt",
		"Coinbase delists several tokens from spot trading":                    "delist",
		"SEC charges major crypto exchange with operating unregistered broker": "regulatory",
		"SEC sues exchange over securities violations":                         "regulatory",
		"Brazil bans crypto exchange operations":                               "regulatory",
		"Major exchange declares insolvency, freezes customer funds":           "collapse",
		"Protocol collapse sends token to zero in death spiral":                "collapse",
	}
	for title, want := range hit {
		got, ok := familyOf(title)
		if !ok || got != want {
			t.Fatalf("title=%q want=%s hit got=%s ok=%v", title, want, got, ok)
		}
	}
	miss := []string{
		"Bitcoin drops 8% in broad crypto selloff",
		"Ethereum price crashes below key support level",
		"Fed signals rate pause, markets rally",
		"Exchange announces new listing and fee cuts",
		"Stablecoin issuer reports strong quarterly growth",
		"Token unlock schedule sparks community debate",
		"Whale moves 10,000 BTC to cold storage",
	}
	for _, title := range miss {
		if fam, ok := familyOf(title); ok {
			t.Fatalf("误报 title=%q fam=%s", title, fam)
		}
	}
}

// RSS 解包面——rss2 item 三字段+guid 兜底+日期多版式。
func TestRSSParse(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0"><channel>
	<item><title>Protocol exploited for $100M</title><link>https://x.com/a1</link>
	<guid>g1</guid><pubDate>Fri, 05 Dec 2025 12:00:00 +0000</pubDate></item>
	<item><title>Bitcoin holds gains</title><link>https://x.com/a2</link>
	<pubDate>Fri, 05 Dec 2025 13:00:00 GMT</pubDate></item>
	</channel></rss>`
	var doc rssDoc
	if err := xml.Unmarshal([]byte(feed), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(doc.Channel.Items) != 2 {
		t.Fatalf("items=%d", len(doc.Channel.Items))
	}
	it := doc.Channel.Items[0]
	if it.Title != "Protocol exploited for $100M" || it.Link != "https://x.com/a1" {
		t.Fatalf("item 字段错: %+v", it)
	}
	if at := parseRSSDate(it.PubDate); at.IsZero() || at.Year() != 2025 {
		t.Fatalf("pubDate 解析败: %v", at)
	}
}

// 回放锚：USDe 脱锚窗（2024-08-05 Ethena USDe ~5% 脱锚）同型标题族
// 必须滤出 depeg 升件族——验收「历史脱锚日关键词滤出率」。
func TestUSDeDepegReplay(t *testing.T) {
	window := []string{
		"Ethena USDe stablecoin depegs below $0.95 as redemptions surge",
		"USDe depeg to $0.93 triggers forced selling across DeFi",
		"Ethena pauses USDe minting after brief depeg event",
	}
	for _, title := range window {
		fam, ok := familyOf(title)
		if !ok || fam != "depeg" {
			t.Fatalf("脱锚窗标题漏滤: %q fam=%s ok=%v", title, fam, ok)
		}
	}
	// 同窗常态标题不误报
	normal := []string{
		"Ethena expands USDe to new chain, TVL hits record",
		"Stablecoin market share climbs as USDe gains adoption",
	}
	for _, title := range normal {
		if fam, ok := familyOf(title); ok {
			t.Fatalf("脱锚窗常态误报: %q fam=%s", title, fam)
		}
	}
}

func TestParseRSSDateMulti(t *testing.T) {
	for _, s := range []string{
		"Fri, 05 Dec 2025 12:00:00 +0000",
		"Fri, 05 Dec 2025 12:00:00 GMT",
		"2025-12-05T12:00:00Z",
	} {
		if parseRSSDate(s).IsZero() {
			t.Fatalf("日期版式漏: %q", s)
		}
	}
	_ = time.Now // 占位防未用导入
}
