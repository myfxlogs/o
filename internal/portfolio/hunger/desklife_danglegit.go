// desklife_danglegit.go —— O-70330 dangling 闸 git 面：落地主判三径
// 分派（祖先∥patch 等价∥内容等价——desklife_danglecontent.go）+
// cherry-pick 干净判+git 基线解析。git 面仅宿主在场（desklifeGitFn
// 同闸——o-core 容器无 git 无 /opt/o 退化零回归）；真实拍点=tools/
// desklifebeat land_queue 拍（每拍 fetch 保鲜 origin/master）。
package hunger

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// desklifeGitBase master 判面基：origin/master 优先（land_queue 每
// 拍 fetch 保鲜——constarve defaultConstAncestor 同口径），缺席
// 回落 master 本地跟踪（部署树 ff 对齐面）。
func desklifeGitBase(ctx context.Context) (string, error) {
	for _, b := range []string{"origin/master", "master"} {
		if exec.CommandContext(ctx, "git", "-C", desklifeRepo,
			"rev-parse", "--verify", "--quiet", b).Run() == nil {
			return b, nil
		}
	}
	return "", fmt.Errorf("master 基线 ref 不可解（origin/master∥master 俱缺）")
}

// defaultDesklifeLanded 交付落地主判四径：①sha 是 master 祖先
// （merge-base --is-ancestor——merge/ff/直推全覆盖）；②patch 等价
// 上游（git cherry '-'——cherry-pick/rebase/重提交移位面，O-62622
// 实证：收口 sha dangling 但同 patch 275f0bdcd 已落仓=非假闭环）；
// ③票锚等价（deskTicketLanded——收口 sha=合前支尖、同票落地件异
// sha 上 master 的 landq 重并/直部署面，O-70330 全账 9/9 实证补径：
// subject 票号→master log 候选→文件集交叠≥0.6）；④内容等价
// （deskContentLanded——无票号 subject∥票锚失配的 rebase 漂移/
// 跳号改名/压并面）。sha 不在仓对象库=provable 不在 master
// （land_queue 每拍 fetch 全 ref 面已覆）→false 不指控；git 真错
// 上抛（调用侧跳票）。
func defaultDesklifeLanded(ctx context.Context, sha string) (bool, error) {
	if err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"cat-file", "-e", sha+"^{commit}").Run(); err != nil {
		return false, nil
	}
	base, err := desklifeGitBase(ctx)
	if err != nil {
		return false, err
	}
	err = exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"merge-base", "--is-ancestor", sha, base).Run()
	if err == nil {
		return true, nil
	}
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
		return false, fmt.Errorf("祖先判败 %s vs %s: %w", sha, base, err)
	}
	// patch 等价径：git cherry <base> <sha>——sha 行 '-' 前缀=上游
	// 有同 patch-id commit（cherry-pick/rebase 移位实锤）；'+'=无等价；
	// merge commit patch-id 空缺席出表=按不等价计（落地 merge 尖本由
	// 祖先径兜——不祖先的 merge 尖=孤儿面照实判 dangling）。
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"cherry", base, sha).Output()
	if err != nil {
		return false, fmt.Errorf("patch 等价判败 %s: %w", sha, err)
	}
	for _, ln := range strings.Split(string(out), "\n") {
		if f := strings.Fields(ln); len(f) == 2 && f[1] == sha {
			if f[0] == "-" {
				return true, nil
			}
			break // '+'=无 patch 等价——续票锚∥内容等价径
		}
	}
	if ok, err := deskTicketLanded(ctx, sha, base); err != nil || ok {
		return ok, err
	}
	return deskContentLanded(ctx, sha, base) // 票锚/内容双否=dangling 实锤
}

// deskSubjectTids commit subject 票号提取（O-N∥工单#N——commit 头
// 契形全谱在案：[工单:O-N]/[工单#N:]/工单O-N/O-N 裸形）。
func deskSubjectTids(subj string) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, re := range []*regexp.Regexp{deskNoteORe, deskNoteHashRe} {
		for _, m := range re.FindAllStringSubmatch(subj, -1) {
			if n, err := strconv.ParseInt(m[1], 10, 64); err == nil && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// deskDiffPathSet rev 区间 name-only 文件集（-z NUL 分安全径）。
func deskDiffPathSet(ctx context.Context, from, to string) (map[string]bool, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"diff", "--name-only", "-z", from, to).Output()
	if err != nil {
		return nil, fmt.Errorf("diff 文件集装载败 %s..%s: %w", from, to, err)
	}
	m := map[string]bool{}
	for _, p := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if p != "" {
			m[p] = true
		}
	}
	return m, nil
}

// deskCommitPaths commit 落 master 面文件集：merge 取 first-parent
// 口径（landq 合件=全支净贡献），单父取父 diff，根 commit 取空集。
// 复审过 sha=<尖> 落账形：候选集含 merge 与支内 commit 双形——merge
// 侧 diff=全支面、支内侧 diff=单 commit 面，交叠判并集取覆盖最大者。
func deskCommitPaths(ctx context.Context, c string) (map[string]bool, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"rev-list", "--parents", "-n", "1", c).Output()
	if err != nil {
		return nil, fmt.Errorf("commit 父面装载败 %s: %w", c, err)
	}
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return map[string]bool{}, nil
	}
	return deskDiffPathSet(ctx, f[1], c)
}

// deskTicketLanded 票锚等价径（O-70330 全账 9/9 实证补径）：收口
// sha 多为合前支尖——landq 重并/直部署落地件同票异 sha 上 master
// （patch-id 因上下文漂移失明、祖先判结构性不可达、行面判对共享
// 计数器/索引/退役文件假阴）。判据=claim subject 票号→master log
// grep 候选→候选落面文件集与 claim 净 diff（merge-base..sha 全支
// 面）交叠 ≥deskContentCoverMin=同件落地。subject 无票号=false 让
// 位给内容等价径；候选文件集装载败上抛跳票。
func deskTicketLanded(ctx context.Context, sha, base string) (bool, error) {
	subjOut, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"log", "-1", "--format=%s", sha).Output()
	if err != nil {
		return false, fmt.Errorf("claim subject 装载败 %s: %w", sha, err)
	}
	tids := deskSubjectTids(string(subjOut))
	if len(tids) == 0 {
		return false, nil
	}
	pats := make([]string, 0, len(tids)*2)
	for _, t := range tids {
		pats = append(pats, "O-"+strconv.FormatInt(t, 10), "工单#"+strconv.FormatInt(t, 10))
	}
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"log", base, "--extended-regexp", "--format=%H",
		"--grep="+strings.Join(pats, "|"), "-n", "40").Output()
	if err != nil {
		return false, fmt.Errorf("票锚候选检索败 %s: %w", sha, err)
	}
	mbOut, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"merge-base", sha, base).Output()
	if err != nil {
		return false, fmt.Errorf("claim merge-base 装载败 %s: %w", sha, err)
	}
	claimPaths, err := deskDiffPathSet(ctx, strings.TrimSpace(string(mbOut)), sha)
	if err != nil {
		return false, err
	}
	if len(claimPaths) == 0 || len(claimPaths) > deskContentMaxPaths {
		return false, nil // 净 diff 面不可裁——让位内容等价径判
	}
	for _, ln := range strings.Split(string(out), "\n") {
		c := strings.TrimSpace(ln)
		if c == "" || c == sha {
			continue
		}
		candPaths, err := deskCommitPaths(ctx, c)
		if err != nil {
			return false, err
		}
		hit := 0
		for p := range claimPaths {
			if candPaths[p] {
				hit++
			}
		}
		if float64(hit)/float64(len(claimPaths)) >= deskContentCoverMin {
			return true, nil
		}
	}
	return false, nil
}

// defaultDesklifePickClean 自愈径干净判：git merge-tree --write-tree
// --merge-base=<sha>^ <base> <sha> 三方合——rc0=干净可 cherry-pick；
// rc1=冲突需人工；sha^ 不可解（根 commit）/exec 败=上抛（调用侧注
// 「判败」不误导）。
func defaultDesklifePickClean(ctx context.Context, sha string) (bool, error) {
	base, err := desklifeGitBase(ctx)
	if err != nil {
		return false, err
	}
	err = exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"merge-tree", "--write-tree", "--merge-base="+sha+"^",
		base, sha).Run()
	if err == nil {
		return true, nil
	}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("cherry-pick 干净判败 %s: %w", sha, err)
}
