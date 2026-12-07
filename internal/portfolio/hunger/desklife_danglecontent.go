// desklife_danglecontent.go —— O-70330③ 内容等价径主判面：diff 条目
// 装载+逐路径分派+master 史对象集/现行树缓存（行级判件=
// desklife_danglelines.go——check-lines 300 棘轮拆件）。
//
// 判据总纲（claim diff sha^→sha 逐路径，全路径过=landed）：
//
//	A/C/R新档——post-image blob ∈ master 史对象集 ∨ distinctive 行
//	  覆盖兜底（deskNewFileLanded）；
//	M 档——post-image blob ∈ 史集 ∨ 增删行面判（deskModifiedLanded）；
//	D 档——master 现行树该径缺席=删除落地。
//
// 全账实证动机：rebase 上下文漂移/跳号改名/压并使 patch-id 与祖先
// 判双双失明——收口 sha dangling 但交付物内容已在 master 史在案
// （O-27914 同 patch 异位、O-46775 fin_0280→0282 跳号改名、O-30514
// 部署树二周漂移）。
//
// 判据（claim diff sha^→sha 逐路径，全路径过=landed）：
//
//	A/C/R新档——post-image blob ∈ master 史对象集（rev-list --objects
//	  ——blob 寻址与路径无关，改名/挪位不破）∨ 全文件 distinctive
//	  行 ≥0.6 在 master 现行树整行命中（git grep -xF——跳号改名面
//	  唯一残径：内容同仅自指号异则 blob 异、行面同）；
//	M 档——post-image blob ∈ 史集 ∨ 新增 distinctive 行 ≥0.9 ⊆
//	  master 现行文件行集（纯删档反向——被删行 ≥0.9 缺席=删除落地）；
//	D 档——master 现行树该径缺席=删除落地。
//
// 任一路径不过=false（全有全无——部分落地按未落地指控，fail 方向
// 偏严：漏报优于误报——dangling 判词交外席裁不自动处置）；exec
// 败/面过大上抛（调用侧跳票不指控）。
package hunger

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

const (
	deskContentMaxPaths   = 200 // diff 面上限——超帽=不可裁（merge 大件/路径爆）上抛跳票
	deskContentCoverMin   = 0.6 // A 档行覆盖阈（distinctive 行命中比）
	deskContentLineMinR   = 10  // M 档增删行 distinctive 下限（rune）
	deskContentMatchRatio = 0.9 // M 档增删行命中/缺席比阈
	deskDistinctMinR      = 12  // A 档 distinctive 行下限（rune）
	deskDistinctMaxPats   = 40  // A 档 grep 模式上限（最长优先）
)

// deskObjCache master 史对象集+现行树缓存：landq 每拍 fetch 动
// origin/master 则 base 解析 sha 变→重建（rev-list --objects 全仓
// ~4 万对象 <1s 实测）；repo+base 双键防跨仓/跨基线串味。
var deskObjCache = struct {
	sync.Mutex
	repo, base string
	hist       map[string]bool   // 史对象集（commit/tree/blob 同集——blob 比对只命中 blob）
	tree       map[string]string // 现行树 path→blob
}{}

// deskMasterSets master 判面双集装载（缓存命中零 git 调用）。
func deskMasterSets(ctx context.Context, base string) (resolved string, hist map[string]bool, tree map[string]string, err error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"rev-parse", base).Output()
	if err != nil {
		return "", nil, nil, fmt.Errorf("master 基线解析败 %s: %w", base, err)
	}
	resolved = strings.TrimSpace(string(out))
	deskObjCache.Lock()
	defer deskObjCache.Unlock()
	if deskObjCache.repo == desklifeRepo && deskObjCache.base == resolved && deskObjCache.hist != nil {
		return resolved, deskObjCache.hist, deskObjCache.tree, nil
	}
	histOut, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"rev-list", "--objects", resolved).Output()
	if err != nil {
		return "", nil, nil, fmt.Errorf("master 史对象集装载败: %w", err)
	}
	hist = map[string]bool{}
	for _, ln := range strings.Split(string(histOut), "\n") {
		if f := strings.Fields(ln); len(f) > 0 {
			hist[f[0]] = true
		}
	}
	treeOut, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"ls-tree", "-r", resolved).Output()
	if err != nil {
		return "", nil, nil, fmt.Errorf("master 现行树装载败: %w", err)
	}
	tree = map[string]string{}
	for _, ln := range strings.Split(string(treeOut), "\n") {
		// <mode> SP <type> SP <object> TAB <file>
		meta, path, ok := strings.Cut(ln, "\t")
		if !ok {
			continue
		}
		f := strings.Fields(meta)
		if len(f) == 3 && f[1] == "blob" {
			tree[path] = f[2]
		}
	}
	deskObjCache.repo, deskObjCache.base, deskObjCache.hist, deskObjCache.tree = desklifeRepo, resolved, hist, tree
	return resolved, hist, tree, nil
}

// deskLsTree claim 提交现行树 path→blob（post-image blob 查表面）。
func deskLsTree(ctx context.Context, rev string) (map[string]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"ls-tree", "-r", rev).Output()
	if err != nil {
		return nil, fmt.Errorf("claim 树装载败 %s: %w", rev, err)
	}
	m := map[string]string{}
	for _, ln := range strings.Split(string(out), "\n") {
		meta, path, ok := strings.Cut(ln, "\t")
		if !ok {
			continue
		}
		f := strings.Fields(meta)
		if len(f) == 3 && f[1] == "blob" {
			m[path] = f[2]
		}
	}
	return m, nil
}

// deskContentEntry diff --name-status -z 单条目（status+path(s)——
// R/C 双路径序=旧→新）。
type deskContentEntry struct {
	status byte
	paths  []string
}

// deskContentDiff claim 净 diff 条目面（sha^→sha——merge 尖取
// first-parent 口径=合入净贡献）。
func deskContentDiff(ctx context.Context, sha string) ([]deskContentEntry, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"diff", "--name-status", "-z", sha+"^", sha).Output()
	if err != nil {
		return nil, fmt.Errorf("claim diff 装载败 %s: %w", sha, err)
	}
	fields := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	var entries []deskContentEntry
	for i := 0; i < len(fields); {
		st := fields[i]
		i++
		if st == "" {
			continue
		}
		e := deskContentEntry{status: st[0]}
		n := 1
		if e.status == 'R' || e.status == 'C' {
			n = 2
		}
		for j := 0; j < n && i < len(fields); j++ {
			e.paths = append(e.paths, fields[i])
			i++
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// deskContentLanded 内容等价主判：claim diff 逐路径核交付物内容在
// master 史在案——全路径过=landed。面过大/装载败上抛（调用侧跳票）。
func deskContentLanded(ctx context.Context, sha, base string) (bool, error) {
	entries, err := deskContentDiff(ctx, sha)
	if err != nil {
		return false, err
	}
	if len(entries) == 0 || len(entries) > deskContentMaxPaths {
		return false, fmt.Errorf("claim diff 面不可裁 n=%d sha=%s", len(entries), sha)
	}
	resolved, hist, mtree, err := deskMasterSets(ctx, base)
	if err != nil {
		return false, err
	}
	claimTree, err := deskLsTree(ctx, sha)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		ok := false
		switch e.status {
		case 'A', 'T':
			ok, err = deskBlobOrCover(ctx, sha, resolved, path0(e), claimTree, hist)
			if err != nil {
				return false, err
			}
		case 'M':
			ok = deskBlobHit(claimTree, path0(e), hist)
			if !ok {
				ok, err = deskModifiedCover(ctx, sha, resolved, path0(e))
				if err != nil {
					return false, err
				}
			}
		case 'D':
			_, still := mtree[path0(e)]
			ok = !still
		case 'R', 'C':
			// 新路径内容面（R 旧路径须缺席——改名落地=新在旧去）
			ok, err = deskBlobOrCover(ctx, sha, resolved, pathN(e, 1), claimTree, hist)
			if err != nil {
				return false, err
			}
			if ok && e.status == 'R' && len(e.paths) == 2 {
				_, oldStill := mtree[e.paths[0]]
				ok = !oldStill
			}
		default:
			return false, fmt.Errorf("claim diff 态不可裁 status=%c sha=%s", e.status, sha)
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func path0(e deskContentEntry) string {
	if len(e.paths) == 0 {
		return ""
	}
	return e.paths[0]
}

func pathN(e deskContentEntry, i int) string {
	if len(e.paths) <= i {
		return ""
	}
	return e.paths[i]
}

// deskBlobHit post-image blob ∈ master 史对象集（blob 寻址与路径无关）。
func deskBlobHit(claimTree map[string]string, path string, hist map[string]bool) bool {
	b, ok := claimTree[path]
	return ok && hist[b]
}

// deskBlobOrCover blob 史集命中 ∨ 新档行覆盖兜底（A/T 面——调用侧
// 只对新增/改名新路径走行覆盖，M 档走 deskModifiedCover）。
func deskBlobOrCover(ctx context.Context, sha, base, path string, claimTree map[string]string, hist map[string]bool) (bool, error) {
	if deskBlobHit(claimTree, path, hist) {
		return true, nil
	}
	return deskNewFileLanded(ctx, sha, base, path)
}
