// constarve_evidence.go —— O-69700 在制死亡判官物理证据面（constarve.go
// 拆出——check-lines 300 棘轮同 intakecap 注入缝拆件先例）：worktree
// 枚举/commit时戳/祖先判/远端推判/docs-only判//proc进程面/戳域六源
// 全本机实读零登记依赖，包级 fn 变量=单测覆写缝（intakecap 同形）。
package hunger

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// defaultConstarveHost 宿主能力闸：物理证据域（git+/opt/o 仓面）在
// 场才算数——o-core 容器无 git 无 /opt/o（intakecap #68720 hungertick
// intakecap_probe 败 实证同病），hungerTick 内嵌径 capability gate
// 静默让位不刷败账；真实拍点=land_queue 拍内 tools/constarvebeat 唤
// 同函数（models 宿主全证据域在场）。
func defaultConstarveHost(ctx context.Context) bool {
	if _, err := exec.LookPath("git"); err != nil {
		return false
	}
	return exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"rev-parse", "--git-dir").Run() == nil
}

// defaultConstWorktrees 在制集枚举：git worktree list --porcelain 全树
// （path/HEAD/branch 三段）+逐 sha 补 commit 时戳（共同对象库可读——
// git show -s 单件 ~ms 级，树数十内零感）。
func defaultConstWorktrees(ctx context.Context) ([]constWorktree, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list 败: %w", err)
	}
	var wts []constWorktree
	var cur *constWorktree
	flush := func() {
		if cur != nil {
			wts = append(wts, *cur)
			cur = nil
		}
	}
	for _, ln := range strings.Split(string(out), "\n") {
		ln = strings.TrimRight(ln, "\r")
		switch {
		case ln == "":
			flush()
		case strings.HasPrefix(ln, "worktree "):
			flush()
			cur = &constWorktree{Path: strings.TrimPrefix(ln, "worktree ")}
		case cur != nil && strings.HasPrefix(ln, "HEAD "):
			cur.Head = strings.TrimPrefix(ln, "HEAD ")
		case cur != nil && strings.HasPrefix(ln, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(ln, "branch "), "refs/heads/")
		}
	}
	flush()
	// commit 时戳补查（零值=该 sha 不可解→证据面判活不判死）。
	for i := range wts {
		if wts[i].Head == "" {
			continue
		}
		ts, err := constCommitTS(ctx, wts[i].Head)
		if err == nil {
			wts[i].CommitTS = ts
		}
	}
	return wts, nil
}

func constCommitTS(ctx context.Context, sha string) (int64, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"show", "-s", "--format=%ct", sha).Output()
	if err != nil {
		return 0, fmt.Errorf("commit 时戳取败 %s: %w", sha, err)
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("commit 时戳非数 %s: %w", sha, err)
	}
	return ts, nil
}

// defaultConstAncestor master 祖先判：HEAD sha 已含 origin/master=已落地。
// origin/master 缺席回落 master 本地跟踪（部署树常态=ff 对齐面）。
func defaultConstAncestor(ctx context.Context, sha string) (bool, error) {
	base := "origin/master"
	if err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"rev-parse", "--verify", "--quiet", base).Run(); err != nil {
		base = "master"
	}
	if err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"merge-base", "--is-ancestor", sha, base).Run(); err != nil {
		// rc1=非祖先（在制合法态）；rc>1/exec 败=真错上抛。
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("祖先判败 %s vs %s: %w", sha, base, err)
	}
	return true, nil
}

// defaultConstRemotePushed 支尖已推判：分支支→origin/<branch> 含 tip
// 即推（远端尖==tip∥tip 是远端尖祖先=全推）；detached→branch -r
// --contains 全远端面兜底。远端跟踪引用由 land_queue 每拍 fetch 保鲜。
func defaultConstRemotePushed(ctx context.Context, wt constWorktree) (bool, error) {
	if wt.Branch != "" {
		remote := "refs/remotes/origin/" + wt.Branch
		if err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
			"rev-parse", "--verify", "--quiet", remote).Run(); err == nil {
			if err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
				"merge-base", "--is-ancestor", wt.Head, remote).Run(); err == nil {
				return true, nil
			} else if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() != 1 {
				return false, fmt.Errorf("远端尖祖先判败 %s: %w", wt.Branch, err)
			}
			return false, nil // 远端支在而尖不在=未推全
		}
		return false, nil // 远端支缺席=未推
	}
	out, err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"branch", "-r", "--contains", wt.Head).Output()
	if err != nil {
		return false, fmt.Errorf("detached 远端面判败 %s: %w", wt.Head, err)
	}
	return len(strings.Fields(string(out))) > 0, nil
}

// defaultConstDocsOnly docs-only 支判：merge-base(origin/master 回落
// master)→tip 差分全中 docs/**|skills/**|*.md=免死判豁免（land_queue
// docs_only_diff 同口径——check_all docs-only 档本无验证链可断）。
// merge-base 不可解/差分面取败=上抛（败=上抛归 hungerTick 自报位同族）。
func defaultConstDocsOnly(ctx context.Context, sha string) (bool, error) {
	base := "origin/master"
	if err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"rev-parse", "--verify", "--quiet", base).Run(); err != nil {
		base = "master"
	}
	mb, err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"merge-base", sha, base).Output()
	if err != nil {
		return false, fmt.Errorf("docs-only 判 merge-base 败 %s: %w", sha, err)
	}
	mbS := strings.TrimSpace(string(mb))
	if mbS == "" {
		return false, fmt.Errorf("docs-only 判 merge-base 空 %s vs %s", sha, base)
	}
	out, err := exec.CommandContext(ctx, "git", "-C", constarveRepo,
		"diff", "--name-only", mbS, sha).Output()
	if err != nil {
		return false, fmt.Errorf("docs-only 判差分败 %s: %w", sha, err)
	}
	for _, p := range strings.Split(string(out), "\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "docs/") || strings.HasPrefix(p, "skills/") ||
			strings.HasSuffix(p, ".md") {
			continue
		}
		return false, nil
	}
	return true, nil
}

// constCheckAllCwds /proc 实读：cwd 命中 check_all.sh 进程的工作目录集
// （cmdline 含 constCheckAllBin 字面量——check_all_mutex_test 等桩测件
// 不命中；land_queue 合流点跑在其自有树不冒名在制树验证）。
func constCheckAllCwds(ctx context.Context) (map[string]bool, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("/proc 枚举败: %w", err)
	}
	set := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid := e.Name()
		if pid[0] < '0' || pid[0] > '9' {
			continue
		}
		cmd, err := os.ReadFile(filepath.Join("/proc", pid, "cmdline"))
		if err != nil || !bytes.Contains(cmd, []byte(constCheckAllBin)) {
			continue
		}
		cwd, err := os.Readlink(filepath.Join("/proc", pid, "cwd"))
		if err != nil {
			continue
		}
		set[cwd] = true
	}
	return set, nil
}

// constTreeBusy 判 cwd 集有无进程落在 wt 树内（cwd==树∥树子径——
// 路径界用 '/' 前缀防 /opt/o-wt/69 误中 /opt/o-wt/697）。
func constTreeBusy(cwds map[string]bool, wtPath string) bool {
	for cwd := range cwds {
		if cwd == wtPath || strings.HasPrefix(cwd, wtPath+"/") {
			return true
		}
	}
	return false
}

// defaultConstStamp 戳域实读：绿戳=已验证（含已落地待合面）；.mode
// 起跑件=跑过未绿（在跑∥跑死残件——保守按活性不判死）。
func defaultConstStamp(sha string) (green bool, started bool) {
	gd, err := intakeGitDir()
	if err != nil {
		return false, false
	}
	if _, err := os.Stat(filepath.Join(gd, "check-green-"+sha)); err == nil {
		green = true
	}
	if _, err := os.Stat(filepath.Join(gd, "check-green-"+sha+".mode")); err == nil {
		started = true
	}
	return green, started
}
