// newsguard.go —— 防御新闻探针（工单O-60840②：RSS 免费面 ingest+
// 黑名单关键词机械过滤，防御优先纯机械零LLM）。黑天鹅级（depeg/
// exploit/halt/delist/SEC/ban 类）=升件 escpost.Insert 聚合一族一帧
// （class=新闻黑天鹅 scope=族键 dedupWindow=24h）；其余=信息档帧
// （probe_info 专用表——O-60840 容量裁定：信息档不入 ops_event
// 事实账，永不占待决队列）。源清单钉死
// feeds const（RSS 免费无 key 面）；误报率=核心质量账——词表只收
// 黑天鹅词不收行情词（crash/drop/selloff 类市场波动非防御事件）。
package newsguard

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/escpost"
	"o/internal/platform/probeinfo"
)

const (
	scanEvery = 10 * time.Minute // escLoop 60s 拍内自节流（新闻面分钟级新鲜度足够）
	infoCap   = 30               // 单拍信息档落件上限（O-60830 契约）
	escWindow = 24 * time.Hour   // 升件族键窗内去重（escpost dedupWindow）
)

// feeds 钉死源清单（RSS 免费无 key——取证在案；新增源=改本表+canonical 注）
var feeds = []struct{ name, url string }{
	{"coindesk", "https://www.coindesk.com/arc/outboundfeeds/rss/"},
	{"cointelegraph", "https://cointelegraph.com/rss"},
	{"decrypt", "https://decrypt.co/feed"},
}

type Detector struct {
	pool   *pgxpool.Pool
	http   *http.Client
	lastAt time.Time
}

func New(pool *pgxpool.Pool) *Detector {
	return &Detector{pool: pool, http: &http.Client{Timeout: 15 * time.Second}}
}

type newsItem struct {
	Feed, Title, Link string
	At                time.Time
	Hash              string
}

func (d *Detector) Scan(ctx context.Context) {
	if d.pool == nil {
		return
	}
	now := time.Now()
	if !d.lastAt.IsZero() && now.Sub(d.lastAt) < scanEvery {
		return
	}
	d.lastAt = now
	var items []newsItem
	for _, f := range feeds {
		got, err := d.pull(ctx, f.name, f.url)
		if err != nil {
			log.Printf("[新闻护] %s 拉取/解包败（fail-closed 该源让位）: %v", f.name, err)
			continue
		}
		items = append(items, got...)
	}
	if len(items) == 0 {
		return
	}
	d.emit(ctx, items)
	probeinfo.Prune(ctx, d.pool, "新闻") // 信息档保留窗顺手清（60d>30d对账窗）
}

type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	Guid    string `xml:"guid"`
	PubDate string `xml:"pubDate"`
}
type rssChannel struct {
	Items []rssItem `xml:"item"`
}
type rssDoc struct {
	Channel rssChannel `xml:"channel"`
}

func (d *Detector) pull(ctx context.Context, name, url string) ([]newsItem, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36")
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var doc rssDoc
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	var out []newsItem
	for _, it := range doc.Channel.Items {
		key := it.Link
		if key == "" {
			key = it.Guid
		}
		if key == "" {
			continue
		}
		h := sha1.Sum([]byte(key))
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		out = append(out, newsItem{Feed: name, Title: title, Link: key,
			At: parseRSSDate(it.PubDate), Hash: hex.EncodeToString(h[:])[:16]})
	}
	return out, nil
}

var rssDateLayouts = []string{
	time.RFC1123Z, time.RFC1123, "Mon, 02 Jan 2006 15:04:05 -0700",
	"Mon, 02 Jan 2006 15:04:05 MST", time.RFC3339,
}

func parseRSSDate(s string) time.Time {
	for _, f := range rssDateLayouts {
		if t, err := time.Parse(f, strings.TrimSpace(s)); err == nil {
			return t
		}
	}
	return time.Now()
}

// ── 黑名单词表（黑天鹅级机械过滤——误报率核心质量账：只收防御事件词，
// 行情波动词一律不收）──

var blackRe = regexp.MustCompile(`(?i)\b(depeg\w*|de-?peg\w*|exploit\w*|hack(?:er|ed|s|ing)?\b|heist|` +
	`(?:halt\w*|suspend\w*|frozen|paus\w+)[^.;!?\n]{0,50}?(?:trading|withdrawals?|deposits?|operations?|transfers?)|` +
	`trading\s+halt\w*|delist\w*|delisting|` +
	`sec\s+(?:charges|sues|suing|sued|action|investigation|subpoena\w*|enforcement)|` +
	`ban(?:ned|s|ning)?\s+(?:in|from|on|crypto|token)|crypto\s+ban\w*|` +
	`insolven\w*|bankrupt\w*|rug\s*pull\w*|funds?\s+(?:drain\w*|siphon\w*|stolen)|` +
	`death\s+spiral|protocol\s+(?:collapse[ds]?|shutdown|shut\s+down)|` +
	`exchange\s+(?:collapse[ds]?|shutdown|shut\s+down|insolven\w*)|` +
	`frozen\s+(?:funds|withdrawals?|assets)|withdrawals?\s+(?:halt\w*|suspend\w*|frozen))`)

// familyOf 首个命中词族——聚合键（一族一帧 24h 窗内去重）。
func familyOf(title string) (string, bool) {
	m := blackRe.FindStringSubmatch(title)
	if m == nil {
		return "", false
	}
	s := strings.ToLower(m[0])
	switch {
	case strings.Contains(s, "depeg") || strings.Contains(s, "de-peg"):
		return "depeg", true
	case strings.Contains(s, "exploit") || strings.Contains(s, "hack") || strings.Contains(s, "heist") ||
		strings.Contains(s, "drain") || strings.Contains(s, "siphon") || strings.Contains(s, "rug"):
		return "exploit", true
	case strings.Contains(s, "halt") || strings.Contains(s, "suspend") || strings.Contains(s, "frozen"):
		return "halt", true
	case strings.Contains(s, "delist"):
		return "delist", true
	case strings.Contains(s, "sec") || strings.Contains(s, "ban"):
		return "regulatory", true
	case strings.Contains(s, "insolven") || strings.Contains(s, "bankrupt") || strings.Contains(s, "collapse") || strings.Contains(s, "shutdown") || strings.Contains(s, "shut down") || strings.Contains(s, "death spiral"):
		return "collapse", true
	}
	return "other", true
}

func (d *Detector) emit(ctx context.Context, items []newsItem) {
	// DB 已落 skey 批量对账（重启零内存依赖——probeinfo.Seen 同原 scope 对账径）
	existing, err := probeinfo.Seen(ctx, d.pool, "新闻", 30*24*time.Hour)
	if err != nil {
		log.Printf("[新闻护] 已见键对账读败（fail-open 空图+PK幂等兜底）: %v", err)
		existing = map[string]bool{}
	}
	infoN := 0
	for _, it := range items {
		scope := "新闻/" + it.Feed + "/" + it.Hash
		if existing[scope] {
			continue
		}
		if fam, hit := familyOf(it.Title); hit {
			// 黑天鹅级→升件（族键聚合+24h 窗去重——同族风暴一帧非逐条；
			// escpost 内部 UndamagedExists 同事务对账，批内重复同被抑）
			note := fmt.Sprintf("新闻黑天鹅 %s 族——%s｜%s｜%s",
				fam, it.Feed, it.Title, it.Link)
			inserted, ierr := escpost.Insert(ctx, d.pool, "新闻黑天鹅", "新闻黑天鹅/"+fam, note, escWindow)
			if ierr != nil {
				log.Printf("[新闻护] 黑天鹅升件写败 %s/%s: %v", it.Feed, it.Hash, ierr)
				continue
			}
			// O-100013：真升件记已见键——去重键=canonical URL hash（probeinfo
			// 30d 记忆穿日界），同 URL 跨日不再复升（自问#103472 三火实证）。
			// 族窗内被 dedup/票抑/经济闸拦下的 URL 不记——窗过后仍可补火
			// （不削真阳性）；信息档 infoN 帽不占（升件非信息档）。
			if inserted {
				if rerr := probeinfo.Record(ctx, d.pool, "新闻", scope, note); rerr != nil {
					log.Printf("[新闻护] 黑天鹅已见键写败 %s: %v", scope, rerr)
				}
				existing[scope] = true
			}
			continue // 黑天鹅帧不另落信息档（升件行已载全要素）
		}
		// 信息档——probe_info 专用表（O-60840 容量裁定：信息档不入
		// ops_event 事实账，永不占待决队列）
		if infoN >= infoCap {
			continue
		}
		note := fmt.Sprintf("新闻信息档 %s——%s｜%s", it.Feed, it.Title, it.Link)
		if err := probeinfo.Record(ctx, d.pool, "新闻", scope, note); err != nil {
			log.Printf("[新闻护] 信息档写败 %s: %v", scope, err)
			continue
		}
		existing[scope] = true
		infoN++
	}
}
