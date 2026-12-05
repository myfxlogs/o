// constarve.go —— O-69700 施工饥饿探针（在制死亡判官——hungerTick 同槽
// dispstarve 旁位；票面实证：票生命周期四段三段有死亡判官——立案
// dispstarve+合并 landq_starved，独在制中段裸奔：票被领、worker开工、
// 会话蒸发在验证/推支前夜，commit躺本地支无人知）：
//
//	判据面（全物理证据零登记依赖——worktree/git/进程/戳四源实读，
//	证据实现=constarve_evidence.go 拆件同包）：
//	在制集=git worktree list 全树中 HEAD 非 origin/master 祖先者
//	（master 已含尖=已落地勿报）；逐树五连判全中→疑似死亡：
//	  ①末 commit 龄 > dm.hunger.constarve_hours（缺省 4h=check_all
//	    一轮+缓冲，热启同族形制 fail-closed）；
//	  ②无 check_all 进程 cwd 指向该树（/proc 实读——正在验证/
//	    排队等锁=活性勿报）；
//	  ③无该 sha 绿戳 check-green-<sha>∧无 .mode 起跑件（戳域宿主=
//	    git-common-dir 同 intakecap intakeGitDir 径）；
//	  ④支尖未推远端（origin/<branch> 不含 tip；detached 兜
//	    branch -r --contains 全远端面）；
//	  ⑤支内票号（支名/树名数字段→O-<n>）无接票/施工收口新事件
//	    （票龄窗同阈——票还在动=活性勿报）。
//	边界豁免：docs-only 支（merge-base 差分全中 docs/**|skills/**|
//	*.md——land_queue docs_only_diff 同口径）免死判——check_all
//	docs-only 档本无验证链可断，不判死防伪火（spec「同 dispstarve
//	例」钦定面）。
//	五连全中→聚合升件 esc_scope=construction_starved（末commit龄/
//	支内票号/在制sha 载 note——处置归唤知：续验推支/重派/判废）；
//	24h 同窗去重 droughtDedupHours 同族例（票抑闸 escpost 内件）。
//	件②同拍量表行 ticket=construction_wip：在制数/活性数/疑死数/
//	免验docs数/最老在制龄——管道健康自观数据面（63600 量表同谱）。
//
// 边界钉死：只报「提交已躺够阈值且全程零下游物证」——写码中未提交
// 态不在判据面（HEAD=master 祖先天然滤）；探针纯读零写——判读升件
// 归 escpost 唯一径，禁碰 worker 进程/worktree 本体（处置权归唤知席）。
// 与 O-69100 nerve_census 分工：普查守常驻器官搏动，本件守一次性
// 工单生命周期——在制工单非器官不入普查册。
package hunger

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

const (
	constarveClass    = "管道" // esc_class 分族键（管道自防面——intakecap 同族）
	constarveScope    = "construction_starved"
	constarvePanTkt   = "construction_wip" // 件②量表 ticket
	constarveRepo     = "/opt/o"           // 部署树仓径（intakecap intakeRepo 同锚）
	constCheckAllBin  = "check_all.sh"
	constTicketEvents = "('接票','施工收口')" // 票龄窗活性事件集（spec 钦定两事件）
)

// constWorktree 在制树事实行（porcelain 解析+commit 时戳补查）。
type constWorktree struct {
	Path     string // worktree 绝对径
	Head     string // HEAD sha（40hex）
	Branch   string // refs/heads/X→"X"；""=detached
	CommitTS int64  // HEAD commit unix 秒（零值=未取——证据面不入判死）
}

// 注入缝（intakecap 同形——包级覆写锚；生产=缺省本机实读，单测覆写
// 后 defer 还原，包内串行无竞）。实读实现全在 constarve_evidence.go。
var (
	constarveHostFn      func(ctx context.Context) bool                            = defaultConstarveHost
	constarveWorktreesFn func(ctx context.Context) ([]constWorktree, error)        = defaultConstWorktrees
	constarveAncestorFn  func(ctx context.Context, sha string) (bool, error)       = defaultConstAncestor
	constarveRemoteFn    func(ctx context.Context, wt constWorktree) (bool, error) = defaultConstRemotePushed
	constarveProcFn      func(ctx context.Context) (map[string]bool, error)        = constCheckAllCwds
	constarveStampFn     func(sha string) (green bool, started bool)               = defaultConstStamp
	constarveDocsOnlyFn  func(ctx context.Context, sha string) (bool, error)       = defaultConstDocsOnly
)

// constTicketRe 支内票号提取：支名/树名连续数字段≥4位（O-票号制——
// feat/69600-x→69600；batch-59415-59440-…→多票全取；短数字=版本/
// 序号非票号不取）。
var constTicketRe = regexp.MustCompile(`\d{4,}`)

func constBranchTickets(branch, wtPath string) []string {
	src := branch
	if src == "" {
		src = filepath.Base(wtPath)
	} else {
		src += "|" + filepath.Base(wtPath) // 支名+树名并集——改名支双锚兜底
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range constTicketRe.FindAllString(src, -1) {
		t := "O-" + m
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// constTicketAlive 票龄窗活性：支内票号任一有接票/施工收口事件龄
// <阈值窗→票还在动=活性勿报（spec「无该票收口/接票新事件」钦定面）。
// 无票号可提取=跳过本判（物证不足不判死——其余四连仍可定罪）。
func (s *Sensor) constTicketAlive(ctx context.Context, tickets []string, th time.Duration) (bool, error) {
	if len(tickets) == 0 {
		return false, nil
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN `+constTicketEvents+` AND ticket = ANY($1)
		AND ts > now() - make_interval(secs => $2)`,
		tickets, int(th.Seconds())).Scan(&n); err != nil {
		return false, fmt.Errorf("票龄活性读败: %w", err)
	}
	return n > 0, nil
}

// constVerdict 单树判读结果（量表明细+升件载体共用）。
type constVerdict struct {
	WT          constWorktree
	Tickets     []string
	AgeH        float64
	Ancestor    bool // master 已含尖=已落地
	Busy        bool // check_all 进程在树
	Green       bool // 绿戳在
	Started     bool // .mode 起跑件在
	Pushed      bool // 支尖已推远端
	TicketAlive bool // 票龄窗有接票/收口新事件
	DocsOnly    bool // docs-only 差分=免死判豁免（check_all docs-only 档无验证链可断）
	Dead        bool // 五连全中=疑似死亡
}

// ProbeConstructionStarve 在制死亡一拍：阈键热读→在制集枚举→逐树
// 五连判→疑死聚合升件+件②全景量表行（零疑死也落量表——自观面
// 常态帧非仅病时帧）。全败上抛归 hungerTick 自报位同族约定。
func (s *Sensor) ProbeConstructionStarve(ctx context.Context) error {
	// 宿主能力闸先判：证据域缺席宿主（o-core 容器面）静默让位——
	// 非探针病不刷败账，真实拍点归 models 侧 constarvebeat 壳。
	if !constarveHostFn(ctx) {
		return nil
	}
	thH, err := s.cfg.GetFloat("dm.hunger.constarve_hours")
	if err != nil {
		return fmt.Errorf("在制死亡阈键不可读: %w", err)
	}
	if thH <= 0 {
		return fmt.Errorf("在制死亡阈非正（%v——键值坏 fail-closed）", thH)
	}
	th := time.Duration(thH * float64(time.Hour))

	wts, err := constarveWorktreesFn(ctx)
	if err != nil {
		return err
	}
	cwds, err := constarveProcFn(ctx)
	if err != nil {
		return fmt.Errorf("check_all 进程面读败: %w", err)
	}

	var inflight []constVerdict // 在制集（非祖先）全量——量表分母
	var dead []constVerdict     // 五连全中疑死集
	var oldestH float64
	docsOnlyN := 0
	for _, wt := range wts {
		if wt.Head == "" {
			continue
		}
		anc, err := constarveAncestorFn(ctx, wt.Head)
		if err != nil {
			return err
		}
		if anc {
			continue // 已落地勿报（master 已含尖）
		}
		v := constVerdict{WT: wt, Tickets: constBranchTickets(wt.Branch, wt.Path)}
		if wt.CommitTS > 0 {
			v.AgeH = s.now().Sub(time.Unix(wt.CommitTS, 0)).Hours()
			if v.AgeH > oldestH {
				oldestH = v.AgeH
			}
		}
		// docs-only 豁免先判（免死判——不入五连，量表单列免验数）。
		do, err := constarveDocsOnlyFn(ctx, wt.Head)
		if err != nil {
			return err
		}
		v.DocsOnly = do
		v.Busy = constTreeBusy(cwds, wt.Path)
		v.Green, v.Started = constarveStampFn(wt.Head)
		pushed, err := constarveRemoteFn(ctx, wt)
		if err != nil {
			return err
		}
		v.Pushed = pushed
		alive, err := s.constTicketAlive(ctx, v.Tickets, th)
		if err != nil {
			return err
		}
		v.TicketAlive = alive

		// 五连判：龄超阈∧无验证进程∧无戳/起跑件∧未推∧票静默；
		// docs-only 支免判（check_all docs-only 档无验证链可断）。
		v.Dead = !v.DocsOnly && v.AgeH > thH && !v.Busy && !v.Green &&
			!v.Started && !v.Pushed && !v.TicketAlive
		inflight = append(inflight, v)
		if v.Dead {
			dead = append(dead, v)
		} else if v.DocsOnly {
			docsOnlyN++
		}
	}

	// 件②全景量表行（常态帧——零疑死也落，自观面非仅病时帧）。
	// 活性=在制−疑死−免验docs（docs-only 非活性非死——单列免验数）。
	aliveN := len(inflight) - len(dead) - docsOnlyN
	panNote := fmt.Sprintf("在制worktree=%d 活性=%d 疑死=%d 免验docs=%d 最老在制龄=%.1fh 阈=%.0fh——%s",
		len(inflight), aliveN, len(dead), docsOnlyN, oldestH, thH,
		constPanDetail(inflight, dead))
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,'量表',$2,$3)`,
		hungerSeat, constarvePanTkt, panNote); err != nil {
		return fmt.Errorf("在制全景量表落败: %w", err)
	}

	// 件①疑死聚合升件（24h 同窗去重 droughtDedupHours 同族例）。
	if len(dead) == 0 {
		return nil
	}
	var b strings.Builder
	for i, d := range dead {
		if i > 0 {
			b.WriteString("；")
		}
		fmt.Fprintf(&b, "%s[%s] 票=%s sha=%s 龄=%.1fh",
			filepath.Base(d.WT.Path), d.WT.Branch, strings.Join(d.Tickets, ","),
			shortSHA(d.WT.Head), d.AgeH)
	}
	_, err = escpost.Insert(ctx, s.pool, constarveClass, constarveScope,
		fmt.Sprintf("管道/construction_starved: 在制死亡判官——五连判全中疑似死亡 %d 树：%s——末commit龄/支内票号/在制sha 载上，处置归唤知（续验推支/重派/判废；O-69700 双尸实证根修）",
			len(dead), b.String()), droughtDedupHours*time.Hour)
	return err
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// constPanDetail 量表明细段：疑死树点名+在制树计数摘要（活性树不逐
// 一点——全景帧载数不载名，疑死树名=处置入口）。
func constPanDetail(inflight, dead []constVerdict) string {
	if len(dead) == 0 {
		return "无疑死"
	}
	var names []string
	for _, d := range dead {
		names = append(names, filepath.Base(d.WT.Path))
	}
	return "疑死明细=" + strings.Join(names, ",")
}
