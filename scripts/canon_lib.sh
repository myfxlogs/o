#!/usr/bin/env bash
# canon_lib.sh —— canon 条目 frontmatter 解析共享件（O-70790）
# canon_entries <repo_root> <条目目录相对路径>：每条目一行
#   path|id|kind|status|scenes(cvs)|first_seen|summary
# scenes 双形皆收：flow `scenes: [a, b]` 与 block `scenes:`+`  - a` 列
# （条目模板 v2 可选字段——缺席=空串，调用侧归「未分类」不猜不补）。
# 解析面=frontmatter 区（---/```yaml 栅栏双式皆收——存量两档畸形
# 实证：栅栏包裹 fm、双 --- 开页）；yaml 库零依赖（键形钉死单行值）。

canon_entries() {
	local root="$1" dir="$2"
	[ -d "$root/$dir" ] || return 0
	awk '
		function flush(fname,   i,n,a) {
			if (id != "") {
				printf "%s|%s|%s|%s|%s|%s|%s\n", fname, id, kind, status, scenes, first_seen, summary
			}
			id=""; kind=""; status=""; scenes=""; first_seen=""; summary=""
			scene_mode=0; state="PRE"; seen_delim=0
		}
		FNR==1 {
			# FILENAME 此时已指新档——先按旧档名结上档数据再换锚
			# （首版 bug：flush 用 FILENAME=新档名→id 跨档错位一行）。
			# 不 next——行1 须落 PRE 块计 seen_delim（常规档行1=---
			# 开页，next 会吞分隔符致全档永卡 PRE 零产出）。
			flush(prevfile)
			prevfile=FILENAME
			state="PRE"; seen_delim=0
		}
		# PRE=找 fm 开页：---/``` 栅栏皆计分隔（seen_delim），
		# 未见分隔前的内容行不入 fm（无 fm 档 body 不误吞）；
		# 首个非分隔非空行且 seen_delim=1 → 入 IN（栅栏 yaml 档
		# 与双 --- 开页档皆由此收）。
		state=="PRE" {
			if ($0 ~ /^---[ \t]*$/ || $0 ~ /^```/) { seen_delim=1; next }
			if ($0 ~ /^[ \t]*$/) next
			if (!seen_delim) next
			state="IN"
		}
		# IN 内 ---/``` 行=收页→POST（此后全行不入）
		state=="IN" && ($0 ~ /^---[ \t]*$/ || $0 ~ /^```/) { state="POST"; next }
		state=="IN" && (/^[a-z_]+:[ \t]/ || /^[a-z_]+:$/) {
			scene_mode=0
			line=$0
			if (line ~ /^id:/)            { sub(/^id:[ \t]*/,"",line); id=line }
			else if (line ~ /^kind:/)     { sub(/^kind:[ \t]*/,"",line); kind=line }
			else if (line ~ /^status:/)   { sub(/^status:[ \t]*/,"",line); status=line }
			else if (line ~ /^first_seen:/) { sub(/^first_seen:[ \t]*/,"",line); first_seen=line }
			else if (line ~ /^summary:/)  { sub(/^summary:[ \t]*/,"",line); summary=line }
			else if (line ~ /^scenes:/) {
				rest=line; sub(/^scenes:[ \t]*/,"",rest)
				if (rest ~ /^\[/) {
					gsub(/[][]/,"",rest)
					n=split(rest,a,/,/)
					for(i=1;i<=n;i++){ gsub(/^[ \t]+|[ \t]+$/,"",a[i]); if(a[i]!="") scenes=(scenes?scenes",":"")a[i] }
				} else if (rest!="") {
					scenes=rest
				} else {
					scene_mode=1
				}
			}
			next
		}
		state=="IN" && scene_mode && /^[ \t]*$/ { next }
		state=="IN" && scene_mode && /^[ \t]*-[ \t]/ {
			item=$0; sub(/^[ \t]*-[ \t]*/,"",item); gsub(/[ \t]+$/,"",item)
			if (item!="") scenes=(scenes?scenes",":"")item
			next
		}
		state=="IN" && scene_mode && /^[ \t]/ { next }
		state=="IN" { scene_mode=0; next }
		{ next }
		END { flush(prevfile) }
	' "$root/$dir"/*.md 2>/dev/null
}
