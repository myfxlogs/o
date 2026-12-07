package main

// directive_gate.go —— O-70310 业主指令→机械闸机嫁面（病灶实证#76328：
// 「暂停开空单」落 ops_event=记忆非控制——hedge 环只读 config 闸不读
// 指令账，手动平空后机械重建空单；先前会话手工翻
// hedge.min_diff_btc=999999 硬扳=延迟+无契的临时翻译）。
//
// 三件套（spec 钦定）：
//
//	①机嫁面——seat='业主' 指令行（令/业主令/告知/优先令/记事）逐条
//	  过 directiveRules 词表：收紧词面→cfg.DMSet 直落闸键（参数调整
//	  审计行自动携，证据锚=指令行 id——不再靠会话手工翻译）；放松
//	  词面裸中=待确认信号不动闸；放松须 confirm 词面（确认/批准…+
//	  恢复…）显式确认行才嫁——机嫁只许收紧方向，放松方向须业主
//	  显式 confirm 行（防指令注入放大风险）。
//	②对拍探——每拍对 verify 窗内指令史折叠期望闸态 vs 实际闸值：
//	  指令在账而闸未动=升件信号（escpost.Insert dedup 6h——闸被人工
//	  翻回同样显形：指令与闸态背离本身即事实）。
//	③游标——directive.gate.scan_id 水位（cfg.Set 机器态写径非
//	  DMSet——每拍参数调整行=噪账）；缺席=引导态回扫
//	  boot_lookback_h 窗（存量指令首拍自愈入闸——#76328 部署即嫁）。
//
// 边界声明：词表只收已立案指令形——未匹配指令静默略过（交易指令
// 之外的令面不嫁闸，canon 载扩展径）；闸键写域=dm 册 hedge.*/
// directive.*（机嫁写径与参数调整账同源纪律）。

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/escpost"
)

const (
	directiveGateTicket = "O-70310"
	directiveGateActor  = "directive-gate" // 游标/审计写者名（app_config.updated_by 留痕）
	directiveScanKey    = "directive.gate.scan_id"
	directiveEscClass   = "业主指令"
	directiveDedup      = 6 * time.Hour // 对拍信号去重窗——闸态背离持续期不刷屏
)

// directiveEvents 指令面事件词表——seat='业主' 下的指令载体。
// 参数调整=闸动结果行非指令源不收；升件/工单/复审过/收口/投件=过程
// 件非交易指令不收；告知/记事/优先令=指令同源面收（内容词表自裁——
// 非交易指令自然不命中规则零嫁闸）。
var directiveEvents = []string{"令", "业主令", "告知", "优先令", "记事"}

// directiveRule 指令→闸动规则行。求值序=confirm→tighten→relax
// （confirm 词面自含放松动词最具体先判；tighten 先于 relax——
// 「确认暂停开空」归收紧正确，「恢复开空」裸中不归 confirm 归 pending）。
// 同一 note 对同一 key 多动作=矛盾行跳过+升件（fail-safe 不动闸）。
type directiveRule struct {
	id       string
	key      string         // app_config 闸键
	tighten  *regexp.Regexp // 收紧指令词面→auto-apply tightenV
	relax    *regexp.Regexp // 放松指令词面（裸）→pending 信号不动闸
	confirm  *regexp.Regexp // 放松确认词面→apply relaxV
	tightenV string         // 收紧值（jsonb 字面量）
	relaxV   string         // 放松值
	desc     string         // 人读注记（信号/审计载体）
}

// openShort 词根族——开/做/放/沽空同义面（平空=反向动作不在表——
// 手动平仓类叙述不嫁闸）。
const openShortTerms = `(?:开空|做空|空单|放空|沽空)`

var directiveRules = []directiveRule{
	{
		id:       "hedge.short.pause",
		key:      "hedge.paused",
		tighten:  regexp.MustCompile(`(?:暂停|停止|禁止|禁|不要|别|不准|不得|不许|莫|防止)[^，。；\n]{0,8}` + openShortTerms),
		relax:    regexp.MustCompile(`(?:恢复|继续|解禁|重启|放开|允许|恢复正常)[^，。；\n]{0,8}` + openShortTerms),
		confirm:  regexp.MustCompile(`(?:确认|批准|复准|同意)[^，。；\n]{0,12}(?:恢复|继续|解禁|重启|放开|允许)[^，。；\n]{0,8}` + openShortTerms),
		tightenV: "true",
		relaxV:   "false",
		desc:     "BTC挖矿对冲空腿开仓暂停（hedgeBeat 调仓腿闸——覆盖报表照走）",
	},
}

// directiveAction 单规则对单 note 的求值产物。
type directiveAction int

const (
	actNone         directiveAction = iota // 未命中
	actTighten                             // 收紧——自动嫁
	actPendingRelax                        // 放松裸中——待确认不动闸
	actConfirmRelax                        // 放松确认——嫁 relaxV
)

func (r directiveRule) eval(note string) directiveAction {
	if r.confirm != nil && r.confirm.MatchString(note) {
		return actConfirmRelax
	}
	if r.tighten != nil && r.tighten.MatchString(note) {
		return actTighten
	}
	if r.relax != nil && r.relax.MatchString(note) {
		return actPendingRelax
	}
	return actNone
}

// directiveRow 指令行（id+note——ts 窗径引导态用）。
type directiveRow struct {
	ID   int64  `db:"id"`
	Note string `db:"note"`
}

// directiveRows 指令面读径（seat/event 双闸+排序——三处调用同形）。
func directiveRows(ctx context.Context, pool *pgxpool.Pool, where string, args ...any) ([]directiveRow, error) {
	q := `SELECT id,note FROM ops_event WHERE seat='业主' AND event = ANY($1)` + where + ` ORDER BY id`
	rows, err := pool.Query(ctx, q, append([]any{directiveEvents}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []directiveRow
	for rows.Next() {
		var r directiveRow
		if err := rows.Scan(&r.ID, &r.Note); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// directiveGateTick 单拍三段：游标推进（引导/增量）→逐行机嫁→
// 对拍探。读败上抛归 beat 自报位（下拍重试——目标态在账不在内存）。
func directiveGateTick(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client) error {
	if err := directiveMarry(ctx, pool, cfg); err != nil {
		return err
	}
	return directiveProbe(ctx, pool, cfg)
}

// directiveMarry 游标推进+逐行机嫁。引导态=scan_id 缺席/形坏→回扫
// boot_lookback_h 窗（ts 径——存量指令首拍自愈，部署即把 #76328 类
// 未嫁指令落闸）；增量态=id>水位。
func directiveMarry(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client) error {
	wmRaw, err := cfg.GetString(directiveScanKey)
	if err != nil {
		wmRaw = ""
	}
	wm, _ := strconv.ParseInt(wmRaw, 10, 64)
	var rows []directiveRow
	if wm > 0 {
		rows, err = directiveRows(ctx, pool, ` AND id>$2`, wm)
	} else {
		bootH, berr := cfg.GetFloat("directive.gate.boot_lookback_h")
		if berr != nil || bootH <= 0 {
			bootH = 720
		}
		rows, err = directiveRows(ctx, pool,
			` AND ts > now() - ($2 || ' hours')::interval`,
			strconv.FormatFloat(bootH, 'f', -1, 64))
	}
	if err != nil {
		return fmt.Errorf("directive scan: %w", err)
	}
	maxID := wm
	for _, row := range rows {
		if row.ID > maxID {
			maxID = row.ID
		}
		if err := directiveApply(ctx, pool, cfg, row); err != nil {
			return fmt.Errorf("directive #%d 机嫁败: %w", row.ID, err)
		}
	}
	// 水位推进——引导态无命中行也要落 max(id) 防史窗重扫（引导窗
	// 内零指令=水位拉到当下，旧史永不回扫）。增量态无新行=水位不动
	// （全局 max(id) 每拍都在涨——增量径拉它=每拍空写 config_changed
	// 噪帧，水位只须盖指令行 id 非全事件 id）。
	if maxID <= wm {
		if wm > 0 {
			return nil
		}
		var cur int64
		if err := pool.QueryRow(ctx, `SELECT COALESCE(max(id),0) FROM ops_event`).Scan(&cur); err != nil {
			return fmt.Errorf("directive watermark 读败: %w", err)
		}
		maxID = cur
	}
	if maxID != wm {
		if err := cfg.Set(ctx, directiveScanKey,
			json.RawMessage(strconv.Quote(strconv.FormatInt(maxID, 10))),
			directiveGateActor); err != nil {
			return fmt.Errorf("directive watermark 写败: %w", err)
		}
	}
	return nil
}

// directiveApply 单指令行机嫁：逐规则求值→动作落地。
// 同 key 矛盾动作（同 note 既收紧又确认放松）=跳过+升件 fail-safe。
func directiveApply(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client, row directiveRow) error {
	type pending struct {
		rule directiveRule
		act  directiveAction
		val  string
	}
	var acts []pending
	for _, r := range directiveRules {
		switch a := r.eval(row.Note); a {
		case actTighten:
			acts = append(acts, pending{r, a, r.tightenV})
		case actConfirmRelax:
			acts = append(acts, pending{r, a, r.relaxV})
		case actPendingRelax:
			acts = append(acts, pending{r, a, ""})
		}
	}
	// 同 key 矛盾检测——collect 后逐 key 唯一动作校验。
	seen := map[string]directiveAction{}
	for _, a := range acts {
		if prev, ok := seen[a.rule.key]; ok && prev != a.act {
			note := fmt.Sprintf("指令#%d 矛盾词面同载（key=%s 收紧/放松并见）——机嫁跳过 fail-safe 待人工裁", row.ID, a.rule.key)
			if _, err := escpost.Insert(ctx, pool, directiveEscClass, a.rule.key, note, directiveDedup); err != nil {
				log.Printf("[directive-gate] 矛盾信号落败: %v", err)
			}
			return nil
		}
		seen[a.rule.key] = a.act
	}
	for _, a := range acts {
		switch a.act {
		case actTighten, actConfirmRelax:
			verb := "收紧"
			if a.act == actConfirmRelax {
				verb = "放松(确认行)"
			}
			evidence := fmt.Sprintf("业主令#%d「%s」", row.ID, truncateRunes(row.Note, 60))
			if _, err := cfg.DMSet(ctx, a.rule.key, json.RawMessage(a.val), evidence, directiveGateTicket); err != nil {
				return fmt.Errorf("key=%s %s嫁写败: %w", a.rule.key, verb, err)
			}
			log.Printf("[directive-gate] 指令#%d 机嫁 %s %s=%s", row.ID, a.rule.key, verb, a.val)
		case actPendingRelax:
			note := fmt.Sprintf("指令#%d 放松词面裸中（key=%s %s）——机嫁不放行：闸维持收紧，业主须发『确认…』显式确认行才嫁（防指令注入放大风险）",
				row.ID, a.rule.key, a.rule.desc)
			if _, err := escpost.Observe(ctx, pool, directiveEscClass, a.rule.key, note); err != nil {
				log.Printf("[directive-gate] pending-relax 观测行落败: %v", err)
			}
		}
	}
	return nil
}

// directiveGateBeat 环主件（hedgeBeat 同款——cfg 拍距热读；池/配置
// 缺席面=调用侧装配责任，tick 读败自报位下拍重试）。
func directiveGateBeat(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client) {
	ivl, err := cfg.GetFloat("directive.gate.beat_ivl_s")
	if err != nil || ivl <= 0 {
		ivl = 60
	}
	tk := time.NewTicker(time.Duration(ivl) * time.Second) // sched-exempt-ok：指令机嫁=账本水位驱动的维护拍（目标态在 ops_event+app_config 两读面皆轮询——同 hedgeBeat 先例）
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		if err := directiveGateTick(ctx, pool, cfg); err != nil {
			log.Printf("[directive-gate] 拍败（下拍重试）: %v", err)
		}
	}
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
