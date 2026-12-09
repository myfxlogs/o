// desklife_landpair.go —— O-70300 落地配对祖先语义拆件（desklife.go
// 300 棘轮拆分先例同 desklife_landing/desklife_balance）：簿记面 sha
// 集装载+祖先判注入缝+宿主拍壳入口+ticketLandState 落地机检本体。
// git 面仅宿主在场（o-core 容器无 git 无 /opt/o——constarve 同闸），
// 缺席=字面匹配退化零回归；真实拍点=tools/desklifebeat。
package hunger

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
)

// O-70300 祖先配对注入缝（constarve 同形——包级覆写锚；生产=宿主
// 实读 git+/opt/o，o-core 容器无 git 无 /opt/o 时 desklifeGitFn
// false→祖先径静默退字面匹配零回归，真实拍点=tools/desklifebeat
// 宿主壳 land_queue 拍内唤）。desklifeRepo=git 证据域仓径（O-70330
// dangling 闸同锚——单测覆写指临时仓验真机件）。
var (
	desklifeGitFn      func(ctx context.Context) bool                            = defaultDesklifeGit
	desklifeAncestorFn func(ctx context.Context, anc, desc string) (bool, error) = defaultDesklifeAncestor
	desklifeRepo                                                                 = constarveRepo
)

// defaultDesklifeGit 宿主能力闸：git 在场∧/opt/o 仓可解才算数
// （constarve defaultConstarveHost 同判据——部署树仓径共用 constarveRepo）。
func defaultDesklifeGit(ctx context.Context) bool {
	if _, err := exec.LookPath("git"); err != nil {
		return false
	}
	return exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"rev-parse", "--git-dir").Run() == nil
}

// defaultDesklifeAncestor 祖先判：anc 是 desc 祖先=rc0；rc1=非祖先
// （在制/无关合法态）；sha 不在仓/exec 败=上抛（调用侧 fail-closed
// 跳过不配对——merge-base 读本地对象库 fetch 竞态缺席不误放，
// review-sha-drift-ancestor-semantics 反证条件同口径）。
func defaultDesklifeAncestor(ctx context.Context, anc, desc string) (bool, error) {
	err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"merge-base", "--is-ancestor", anc, desc).Run()
	if err == nil {
		return true, nil
	}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("祖先判败 %s vs %s: %w", anc, desc, err)
}

// deskLandShas 落地簿记 sha 集（O-70300 祖先配对候选面一次装载）：
// 落成/落地行 尖=/尖末=/merge= 40hex 全量 + DEPLOY 部署 rc=0 o-core:
// sha——字面配对仍走 ticketLandState SQL 精确径，本集只喂祖先判
// （git 面缺席时本集加载白付一查，量小无感）。
// O-99590：落定事实面收窄=^(落成|落地 |结案)——列车入列/落地败/
// 落地暂缓非落定事实（desklife_landing 同判据——入队快照/败行尖
// 不喂祖先配对，防「未落地即配对」假证成）。
func (s *Sensor) deskLandShas(ctx context.Context) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE ts > now()-interval '30 days'
		  AND ((seat='落地件' AND event='落地' AND note ~ '^(落成|落地 |结案)')
		    OR (seat='DEPLOY' AND event='部署' AND note ~ 'rc=0' AND note ~ 'o-core:'))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shaRe := regexp.MustCompile(`(?:尖=|尖末=|merge=|o-core:)([0-9a-f]{12,40})(?:[^0-9a-f]|$)`)
	set := map[string]bool{}
	for rows.Next() {
		var note string
		if rows.Scan(&note) != nil {
			continue
		}
		for _, m := range shaRe.FindAllStringSubmatch(note, -1) {
			set[m[1]] = true
		}
	}
	return set, rows.Err()
}

// ProbeDeskLandBeat O-70300 祖先配对宿主拍壳入口：交付实据销同扫——
// git+/opt/o 在场时 ticketLandState 祖先径生效（o-core 容器内嵌径
// desklifeGitFn=false 退字面匹配，双跑幂等——closed 闸+销行 append
// -only 语义不变）。O-70330 追加 dangling 销票免疫闸+在飞探同拍
// （宿主 git 面同闸——容器径整扫秒回零回归）。真实拍点=tools/
// desklifebeat land_queue 拍内唤。
func (s *Sensor) ProbeDeskLandBeat(ctx context.Context) error {
	if err := s.deskDeliveredSweep(ctx); err != nil {
		return err
	}
	return s.deskDanglingSweep(ctx)
}

// ticketLandState O-46996 落地祖先机检（DB 证据径——o-core 无 git 面）：
// ①据行只提显式支尖字段全 sha（sha=/尖=/尖末=/check-green-<40hex>——基线/master 等散文 hex 不作指纹，工单#59415 #59305 误销实证）；
// ②落地件 event=落地 的尖=/尖末= 须与 40 位全 sha 精确匹配（land_queue 净合账——每支落成行尖=支尖全 sha）；DEPLOY 部署 rc=0 o-core:<前缀12> 仍作 FREE ff 合直部署祖先实锤；
// ③O-70300 祖先语义：字面未中时，簿记面 sha 集（尖/尖末/merge/o-core）
//
//	中任一 Y 证成「票面 sha X 是 Y 祖先」=落地配对（同 O-70260
//	review_ok 判据——rebase/merge 移位后尖≠票面sha 字面失明根修；
//	git 仅宿主在场，容器/证败=fail-closed 退字面径不误放）。
//
// 无指纹/无落账=fail-closed 不销（票挂开归唤知验收/巡检——宁留不冤杀）。
// O-70090 拆 sawSha 返回——无指纹票归非码支判（ticketDeliverable）。
// O-71000 拆 landTip 返回——销案行须自载本次采纳的支尖全 sha
// （审计/1206：泛词「尖为master/部署祖先」不可回放哪一尖哪行落地账）。
// 字面配对 landTip=票面 sha（即落地件尖=同值）；祖先配对 landTip=
// 簿记尖（40hex 在案取簿记尖=采纳支尖，非全 sha 退票面 sha——
// 票面 sha 恒 40hex 由 deskNoteShas 钉死）。
// O-99590：①据行票号谓词同源 deskDeliveredSweep——ticket_no 臂
// （O 代票 id≠O 号回执失明实证 #79307）+note 引证头锚 ^.{0,80}；
// ②字面配对落定事实面收窄 ^(落成|落地 |结案)——列车入列/落地败
// 行尖=同支尖字面命中会把「入队/败局」当落定证成（deskLandingSweep
// 同判据——两径同源律）。
func (s *Sensor) ticketLandState(ctx context.Context, id int64, ticketNo string, landShas map[string]bool) (landed, sawSha bool, landTip string) {
	rows, err := s.pool.Query(ctx, `SELECT r.note FROM ops_event r
		WHERE ((r.event ~ '完工|候审|施工收口|工单完工|回执'
		  OR r.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
		  OR (r.event='处置' AND r.note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
		  AND r.note !~ '^复审过[[:space:]]*sha=' AND r.seat NOT IN ('复审席','落地件')
		  AND (r.note ~ ('^.{0,80}O-'||$1||'([^0-9]|$)') OR r.note ~ ('^.{0,80}工单#'||$1||'([^0-9]|$)')
		    OR r.ticket ~ ('^(O-|工单#)?'||$1||'$')
		    OR ($2 <> '' AND (
		      r.note ~ ('^.{0,80}O-'||$2||'([^0-9]|$)')
		      OR r.ticket ~ ('^O-'||$2||'$')))))`,
		strconv.FormatInt(id, 10), ticketNo)
	if err != nil {
		return false, false, "" // 读败 fail-closed 不销
	}
	defer rows.Close()
	seen := map[string]bool{}
	var shas []string
	for rows.Next() {
		var note string
		if rows.Scan(&note) != nil {
			continue
		}
		for _, sha := range deskNoteShas(note) {
			if !seen[sha] {
				seen[sha] = true
				shas = append(shas, sha)
			}
		}
	}
	for _, sha := range shas {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM ops_event l
			WHERE (l.seat='落地件' AND l.event='落地' AND l.note ~ '^(落成|落地 |结案)'
			   AND l.note ~ ('(尖=|尖末=)'||$1||'([^0-9a-f]|$)'))
			   OR (l.seat='DEPLOY' AND l.event='部署' AND l.note ~ 'rc=0' AND l.note ~ ('o-core:'||$2)))`,
			sha, sha[:12]).Scan(&ok); err == nil && ok {
			return true, true, sha
		}
	}
	// O-70300 祖先配对：字面未中→簿记面 sha 集逐枚祖先证（同 O-70260
	// merge-base 判据）。git 面缺席（o-core 容器）/判败=fail-closed
	// 跳过——不配对不误放，票挂开归字面径/销票契形兜。
	if desklifeGitFn != nil && desklifeGitFn(ctx) {
		for _, x := range shas {
			for y := range landShas {
				if y == x {
					continue // 字面集已在上段判过——祖先判只补移位面
				}
				ok, err := desklifeAncestorFn(ctx, x, y)
				if err == nil && ok {
					tip := x
					if len(y) == 40 {
						tip = y // 簿记尖全 sha 在案=采纳支尖实证，更强锚
					}
					return true, true, tip
				}
			}
		}
	}
	return false, len(shas) > 0, ""
}
