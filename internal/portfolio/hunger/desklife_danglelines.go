// desklife_danglelines.go —— O-70330③ 内容等价径行级判件拆件
// （desklife_danglecontent.go 300 棘轮拆分）：distinctive 行提取+
// 空白归一化行覆盖判（git grep -E 空白容忍式+输出归一全等后过滤
// =整行语义——rebase/gofmt 对齐漂移面）+M 档增删行提取+
// rev:path 文件装载基件。
//
// 全账实证动机：收口 sha dangling 但交付物内容已在 master 史在案
// ——rebase 上下文漂移（O-27914 migrate_table.go 后迁他径）、
// 跳号改名（O-46775 fin_0280→0282）、压并移位使 patch-id 与祖先判
// 双双失明；行面判须容忍行内空白重排（gofmt 对齐列漂移实证）。
package hunger

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"unicode/utf8"
)

// deskNormLine 行归一化：全空白段塌缩单空格+两端裁——gofmt 对齐
// 列/缩进漂移容忍面（判据=词序列同非字节同）。
func deskNormLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// deskDistinctLines 全文件 distinctive 行提取（A 档覆盖判模式面）：
// trim 后 rune≥12 且非纯标点行；归一化去重；最长优先封顶 40。
func deskDistinctLines(content string) []string {
	seen := map[string]bool{}
	var lines []string
	for _, ln := range strings.Split(content, "\n") {
		t := deskNormLine(strings.TrimRight(ln, "\r"))
		if utf8.RuneCountInString(t) < deskDistinctMinR || seen[t] {
			continue
		}
		if strings.Trim(t, "{}()[];,.<>/\\+-*=!&|?:'\"`~^%#@$") == "" {
			continue
		}
		seen[t] = true
		lines = append(lines, t)
	}
	sort.Slice(lines, func(i, j int) bool { return len(lines[i]) > len(lines[j]) })
	if len(lines) > deskDistinctMaxPats {
		lines = lines[:deskDistinctMaxPats]
	}
	return lines
}

// deskEREscape POSIX ERE 元字符转义（git grep -E 面——CJK/常规字
// 符直通，转义集=\\.+*?()|[]{}^$）。
func deskEREscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// deskLinePatterns distinctive 行→ERE 整行容忍式（词间 [[:space:]]+
// ——行内任意空白排比命中；两端 [[:space:]]* 容缩进漂移）。
func deskLinePatterns(lines []string) []string {
	pats := make([]string, 0, len(lines))
	for _, ln := range lines {
		fs := strings.Fields(ln)
		if len(fs) == 0 {
			continue
		}
		esc := make([]string, len(fs))
		for i, f := range fs {
			esc[i] = deskEREscape(f)
		}
		pats = append(pats, "^[[:space:]]*"+strings.Join(esc, "[[:space:]]+")+"[[:space:]]*$")
	}
	return pats
}

// deskGrepCover distinctive 行在 master 现行树归一化整行命中计数
// （git grep -E 容忍式扫+输出行归一化全等比对=模式归属——多 -e=OR；
// 输出 <rev>:<path>:<行> 取第三段归一后比对归一模式集）。
func deskGrepCover(ctx context.Context, base string, lines []string) (int, error) {
	pats := deskLinePatterns(lines)
	if len(pats) == 0 {
		return 0, nil
	}
	args := []string{"-C", desklifeRepo, "grep", "-E", "--no-color"}
	for _, p := range pats {
		args = append(args, "-e", p)
	}
	args = append(args, base)
	out, err := exec.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return 0, nil // grep 无命中 rc1=合法零覆盖
		}
		return 0, fmt.Errorf("行覆盖判败: %w", err)
	}
	want := map[string]bool{}
	for _, l := range lines {
		want[l] = true
	}
	hit := map[string]bool{}
	for _, ln := range strings.Split(string(out), "\n") {
		// <rev>:<path>:<content>——rev/path 不含冒号假设（仓内径无冒号件）
		parts := strings.SplitN(ln, ":", 3)
		if len(parts) == 3 {
			if n := deskNormLine(parts[2]); want[n] {
				hit[n] = true
			}
		}
	}
	return len(hit), nil
}

// deskLineCover 行集在 master 现行树覆盖判（阈值参数化——A 档 0.6
// 容跳号改名异号行，M 档 0.9 严增删面）。
func deskLineCover(ctx context.Context, base string, lines []string, minRatio float64) (bool, error) {
	if len(lines) == 0 {
		return false, nil
	}
	need := minRatio
	if len(lines) <= 2 {
		need = 1.0
	}
	hit, err := deskGrepCover(ctx, base, lines)
	if err != nil {
		return false, err
	}
	return float64(hit)/float64(len(lines)) >= need, nil
}

// deskShowFile rev:path 全文（exec 单参安全——path 特殊字符不入 shell）。
func deskShowFile(ctx context.Context, rev, path string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"show", rev+":"+path).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// deskDiffLines claim diff 单路径增/删 distinctive 行提取（M 档判
// 面）：prefix='+'/'-' 剥前缀、归一化、去重、rune≥10 封顶 80；
// diff 元行「\ No newline」非内容行跳过。
func deskDiffLines(ctx context.Context, sha, path, prefix string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", desklifeRepo,
		"diff", sha+"^", sha, "--", path).Output()
	if err != nil {
		return nil, fmt.Errorf("diff 行装载败 %s %s: %w", sha, path, err)
	}
	seen := map[string]bool{}
	var lines []string
	for _, ln := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(ln, prefix) || strings.HasPrefix(ln, prefix+prefix+prefix) {
			continue
		}
		t := deskNormLine(strings.TrimPrefix(ln, prefix))
		if strings.HasPrefix(t, `\`) || utf8.RuneCountInString(t) < deskContentLineMinR || seen[t] {
			continue
		}
		seen[t] = true
		lines = append(lines, t)
		if len(lines) >= 80 {
			break
		}
	}
	return lines, nil
}

// deskNewFileLanded A/R新/C 档行覆盖判：全文件 distinctive 行在
// master 现行树归一化覆盖（blob 史集命中由调用侧先判——本件=跳号
// 改名/异号漂移兜底面）。
func deskNewFileLanded(ctx context.Context, sha, base, path string) (bool, error) {
	content, err := deskShowFile(ctx, sha, path)
	if err != nil {
		return false, fmt.Errorf("新档内容装载败 %s %s: %w", sha, path, err)
	}
	return deskLineCover(ctx, base, deskDistinctLines(content), deskContentCoverMin)
}

// deskModifiedCover M 档行面判：post-image blob 史集命中由调用侧
// 先判；本件=增删行树面——新增 distinctive 行 ≥0.9 在 master 树
// 覆盖=改动落地（径迁/改名不破——树级判不绑原路径）；纯删档反向
// ——被删行缺席率≥0.9=删除落地；增删皆无 distinctive=不可裁 false。
func deskModifiedCover(ctx context.Context, sha, base, path string) (bool, error) {
	added, err := deskDiffLines(ctx, sha, path, "+")
	if err != nil {
		return false, err
	}
	if len(added) > 0 {
		return deskLineCover(ctx, base, added, deskContentMatchRatio)
	}
	removed, err := deskDiffLines(ctx, sha, path, "-")
	if err != nil {
		return false, err
	}
	if len(removed) > 0 {
		hit, err := deskGrepCover(ctx, base, removed)
		if err != nil {
			return false, err
		}
		return float64(hit)/float64(len(removed)) <= 1-deskContentMatchRatio, nil
	}
	return false, nil
}
