// parse.go —— 量表帧机读段解析正本（工单O-70510：契约单源化——
// evidence_ladder/alloc_shadow/alloc_inputs/ladder_exec 四帧族共用
// 「fam=<key> k=v …」空格分字段「 | 」分隔契约；cmd/core 与
// internal/trading/okxgrid 双侧消费同一解析器，禁第二副本漂移）。
package evladder

import "strings"

// ParseSegs note→族键→k=v 字段图（跳过 v= 指纹前缀与异形段；
// 首段 v= 剥前缀后与 fam 同段——fam 键定位不受影响）。
// 解析只认「k=v」形字段——无 = 字段跳过不断图。
func ParseSegs(note string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, seg := range strings.Split(note, " | ") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if strings.HasPrefix(seg, "v=") { // 首段=v=指纹+fam 同段——剥前缀留字段
			i := strings.IndexByte(seg, ' ')
			if i < 0 {
				continue
			}
			seg = seg[i+1:]
		}
		fields := strings.Fields(seg)
		if len(fields) == 0 {
			continue
		}
		kv := map[string]string{}
		for _, f := range fields {
			if i := strings.IndexByte(f, '='); i > 0 {
				kv[f[:i]] = f[i+1:]
			}
		}
		if fam, ok := kv["fam"]; ok {
			out[fam] = kv
		}
	}
	return out
}
