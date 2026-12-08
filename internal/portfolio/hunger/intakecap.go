// intakecap.go —— WIP帽背压探针（工单O-68300 件A——2026-12-05 清场实证
// 13支积压根修：进水口无机械背压，造支速>吞咽速零反馈）：
//
//	机械三数（纯算术零LLM——机制票 P-A 钦定）：
//	①在飞工程支数=远端 feat/fix 支尖非 origin/master 祖先者（git 注入件，
//	  缺省=本机 /opt/o 仓面 for-each-ref --no-merged 实读）；
//	②landq 滞留=末次「列车入列/落成」距今小时（NULL=从无落成史=按陈判）；
//	③复审缺口=施工收口行龄>24h 且其 sha 无复审过行的张数。
//	辅数③：在飞支中绿戳龄>36h（将过 48h 期）支数。
//
// 状态机（拍距 15min——hungerTick 6h 同槽不够快，独立 intakeCapLoop 槽）：
// 在飞>3→观测行 esc_scope=intake_freeze（迁移沿写一次，稳态不重写）；
// 回落≤3 且 freeze 在案→intake_resume。三辅数异常同构 fp=open/clear
// 迁移沿写（note 载实测数）。dispatch_worker.sh 件A闸读 freeze/resume
// 最新行判冻结——探针只写信号不分类不起草（五环律）。
//
// 写径=escpost.Observe 唯一径（O-60830 火力纪律——信息档不入待决队列，
// 机械闸消费非升件请求；esc_class/esc_scope 照填保分族查询面）。
package hunger

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"o/internal/platform/escpost"
)

const (
	intakeCapClass    = "管道" // esc_class 分族键（管道自防面）
	intakeFreezeScope = "intake_freeze"
	intakeResumeScope = "intake_resume"
	intakeAuxLandq    = "intake_aux_landq"  // landq 滞留辅数
	intakeAuxStamp    = "intake_aux_stamp"  // 戳龄将过期辅数
	intakeAuxReview   = "intake_aux_review" // 复审缺口辅数
	intakeWipCap      = 3                   // 在飞支硬帽（机制票钉值）
	intakeLandqStaleH = 24.0                // landq 滞留阈（小时）
	intakeStampStale  = 36 * time.Hour      // 戳龄将过期阈（48h 期前 12h 预警带）
	intakeReviewGapH  = 24                  // 复审缺口龄阈（小时——SQL 内实算）
)

// InflightBranch 在飞支事实行（名=feat/fix 短名，Tip=远端尖全 sha）。
type InflightBranch struct {
	Name string
	Tip  string
}

// intakeRepo 部署树仓径（绿戳/远端跟踪引用宿主——land_queue REPO 同锚
// /opt/o；探针宿主=盒内 o-core 同机）。
const intakeRepo = "/opt/o"

// 注入缝（包级覆写锚——hunger.go 棘轮满不增 Sensor 字段；生产=
// 缺省本机仓面实读，单测覆写后 defer 还原，包内串行无竞）。
var (
	intakeHostFn     func(ctx context.Context) bool                      = defaultConstarveHost
	intakeInflightFn func(ctx context.Context) ([]InflightBranch, error) = defaultInflightBranches
	intakeStampAgeFn func(tip string) (time.Duration, bool)              = defaultStampAge
)

// defaultInflightBranches 缺省在飞支枚举：refs/remotes/origin/{feat,fix}/*
// 中 tip 非 origin/master 祖先者（for-each-ref --no-merged 单遍——landq
// 同径 refs 集子集；远端跟踪引用由 land_queue 每拍 fetch 保鲜）。
func defaultInflightBranches(ctx context.Context) ([]InflightBranch, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", intakeRepo,
		"for-each-ref", "--format=%(refname:short) %(objectname)",
		"--no-merged", "origin/master",
		"refs/remotes/origin/feat/*", "refs/remotes/origin/fix/*").Output()
	if err != nil {
		return nil, fmt.Errorf("git for-each-ref 败: %w", err)
	}
	var bs []InflightBranch
	for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if ln == "" {
			continue
		}
		f := strings.Fields(ln)
		if len(f) != 2 {
			continue
		}
		bs = append(bs, InflightBranch{
			Name: strings.TrimPrefix(f[0], "origin/"), Tip: f[1]})
	}
	return bs, nil
}

var (
	intakeGDOnce sync.Once
	intakeGDDir  string
	intakeGDErr  error
)

// intakeGitDir 部署树 git-common-dir（绿戳宿主——戳文件与 land_queue
// stamp_age_s 同径 $gd/check-green-<sha>）。
func intakeGitDir() (string, error) {
	intakeGDOnce.Do(func() {
		out, err := exec.Command("git", "-C", intakeRepo,
			"rev-parse", "--path-format=absolute", "--git-common-dir").Output()
		if err != nil {
			intakeGDErr = fmt.Errorf("git-common-dir 解析败: %w", err)
			return
		}
		intakeGDDir = strings.TrimSpace(string(out))
	})
	return intakeGDDir, intakeGDErr
}

// defaultStampAge 缺省戳龄：check-green-<tip> mtime 龄；戳缺席=ok=false
// （无戳支不入「将过期」集——缺戳是另一病面非本辅数域）。
func defaultStampAge(tip string) (time.Duration, bool) {
	gd, err := intakeGitDir()
	if err != nil {
		return 0, false
	}
	st, err := os.Stat(filepath.Join(gd, "check-green-"+tip))
	if err != nil {
		return 0, false
	}
	return time.Since(st.ModTime()), true
}

// ProbeIntakeCap WIP帽背压一拍：三数+辅数机械算→freeze/resume 迁移沿
// 写+三辅数 fp 迁移沿写。全败上抛归调用槽自报（hungerTick/intakeCapLoop
// 同款败情隔离位约定）。
func (s *Sensor) ProbeIntakeCap(ctx context.Context) error {
	// 宿主能力闸先判：o-core 容器面无 git/仓面时静默让位——证据域缺席
	// 非探针病，进 probe 只会把 environment 缺口刷成 intakecap_probe 败账
	// （O-69700 constarve 同契；真实拍点归具备宿主能力的落地侧）。
	if !intakeHostFn(ctx) {
		return nil
	}
	branches, err := intakeInflightFn(ctx)
	if err != nil {
		return err
	}
	n := len(branches)

	// 辅数① landq 滞留：末次「列车入列|落成」距今小时（seat=落地件
	// event=落地——land_queue fact() 唯一写面；从无落成史=NULL 按陈判）。
	var landqH *float64
	if err := s.pool.QueryRow(ctx, `SELECT EXTRACT(EPOCH FROM (now()-max(ts)))/3600.0
		FROM ops_event WHERE seat='落地件' AND event='落地'
		AND note ~ '列车入列|落成'`).Scan(&landqH); err != nil {
		return fmt.Errorf("landq滞留读败: %w", err)
	}
	landqOpen := landqH == nil || *landqH > intakeLandqStaleH

	// 辅数② 复审缺口：施工收口行龄>24h 且其 sha 无复审过行（sha 对齐
	// ——复审过 note 定稿形「复审过 sha=<40>」；支重基新 sha 另起收口行
	// 各自计，语义=每张收口须配对复审）。
	var gapN int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event c
		WHERE c.event='施工收口' AND c.ts < now() - make_interval(hours => $1)
		AND c.note ~ 'sha=[0-9a-f]{40}'
		AND NOT EXISTS (SELECT 1 FROM ops_event r
			WHERE substring(r.note from '^复审过[[:space:]]*sha=[[:space:]]*([0-9a-f]{40})')
			= substring(c.note from 'sha=[[:space:]]*([0-9a-f]{40})'))`,
		intakeReviewGapH).Scan(&gapN); err != nil {
		return fmt.Errorf("复审缺口读败: %w", err)
	}

	// 辅数③ 戳龄将过期：在飞支中绿戳龄>36h 支数（戳缺席不入集）。
	stampStaleN := 0
	for _, b := range branches {
		if age, ok := intakeStampAgeFn(b.Tip); ok && age > intakeStampStale {
			stampStaleN++
		}
	}

	// 主信号 freeze/resume：迁移沿写（scope 即态——稳态不重写防刷屏）。
	var curScope *string
	if err := s.pool.QueryRow(ctx, `SELECT esc_scope FROM ops_event
		WHERE seat='探测席' AND event='观测'
		AND esc_scope IN ($1,$2)
		ORDER BY id DESC LIMIT 1`, intakeFreezeScope, intakeResumeScope).Scan(&curScope); err != nil {
		// 无行=curScope nil（pgx.ErrNoRows——首拍合法态非败）
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("freeze态读败: %w", err)
		}
	}
	wantFreeze := n > intakeWipCap
	curFreeze := curScope != nil && *curScope == intakeFreezeScope
	if wantFreeze && !curFreeze {
		if _, err := escpost.Observe(ctx, s.pool, intakeCapClass, intakeFreezeScope,
			intakeFreezeNote(branches, n, landqH, gapN, stampStaleN)); err != nil {
			return fmt.Errorf("freeze行落败: %w", err)
		}
	} else if !wantFreeze && curFreeze {
		if _, err := escpost.Observe(ctx, s.pool, intakeCapClass, intakeResumeScope,
			fmt.Sprintf("WIP帽背压 intake_resume：在飞支=%d≤%d 回落——进水口解冻（实测 branches=%s）",
				n, intakeWipCap, intakeBranchList(branches))); err != nil {
			return fmt.Errorf("resume行落败: %w", err)
		}
	}

	// 辅数信号：fp=open/clear 迁移沿写（note 首词 fp= 态签，latest 行
	// 含 fp=open 判在案——复位/重启后态自库恢复不重演）。
	type auxSig struct {
		scope string
		open  bool
		note  string
	}
	landqTxt := "从无落成史"
	if landqH != nil {
		landqTxt = fmt.Sprintf("%.1fh", *landqH)
	}
	auxes := []auxSig{
		{intakeAuxLandq, landqOpen, fmt.Sprintf(
			"fp=%s WIP帽辅数 landq滞留=%s 阈>%dh——末次列车入列/落成距今（O-68300 件A辅数①）",
			fpState(landqOpen), landqTxt, int(intakeLandqStaleH))},
		{intakeAuxStamp, stampStaleN > 0, fmt.Sprintf(
			"fp=%s WIP帽辅数 戳龄将过期=%d支 阈>%s——在飞支绿戳龄逼近48h期（O-68300 件A辅数③）",
			fpState(stampStaleN > 0), stampStaleN, intakeStampStale)},
		{intakeAuxReview, gapN > 0, fmt.Sprintf(
			"fp=%s WIP帽辅数 复审缺口=%d张 阈=收口龄>%dh无复审过行（O-68300 件A辅数②）",
			fpState(gapN > 0), gapN, intakeReviewGapH)},
	}
	for _, a := range auxes {
		if err := s.intakeAuxEdge(ctx, a.scope, a.open, a.note); err != nil {
			return err
		}
	}
	return nil
}

func fpState(open bool) string {
	if open {
		return "open"
	}
	return "clear"
}

func intakeBranchList(bs []InflightBranch) string {
	var names []string
	for _, b := range bs {
		names = append(names, b.Name)
	}
	return strings.Join(names, ",")
}

func intakeFreezeNote(bs []InflightBranch, n int, landqH *float64,
	gapN, stampStaleN int) string {
	landqTxt := "从无落成史"
	if landqH != nil {
		landqTxt = fmt.Sprintf("%.1fh", *landqH)
	}
	return fmt.Sprintf("WIP帽背压 intake_freeze：在飞支=%d>%d（%s） landq滞留=%s 复审缺口=%d 戳龄超龄=%d——机械三数零LLM，工单桌停派新件至 resume（O-68300 件A）",
		n, intakeWipCap, intakeBranchList(bs), landqTxt, gapN, stampStaleN)
}

// intakeAuxEdge 辅数迁移沿写：latest 信号行 fp 态与现测异→写一行
// （open→clear 复位行同构——信号生命周期闭环可机读）。
func (s *Sensor) intakeAuxEdge(ctx context.Context, scope string, open bool, note string) error {
	var lastNote *string
	err := s.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE seat='探测席' AND event='观测' AND esc_scope=$1
		ORDER BY id DESC LIMIT 1`, scope).Scan(&lastNote)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("辅数态读败 scope=%s: %w", scope, err)
	}
	wasOpen := lastNote != nil && strings.Contains(*lastNote, "fp=open")
	if wasOpen == open {
		return nil // 稳态不重写
	}
	if _, err := escpost.Observe(ctx, s.pool, intakeCapClass, scope, note); err != nil {
		return fmt.Errorf("辅数信号落败 scope=%s: %w", scope, err)
	}
	return nil
}
