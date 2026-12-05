#!/usr/bin/env bash
# recall.sh —— 唤知会话 KB 召回件（T-0521：经验库只写不读病灶根修——
# 教训矿 canon 入库而处置面无召回径,库攒了没人查）。
# 语义：扫未决升件信号面→抽域键（esc_scope/esc_class 原子词+note 内
# ascii 域词）→按词面命中数排条目→TOP8 案卷行吐 stdout——run.sh 拼进
# 会话 prompt,每场会话起手头已带命中案卷（先查案再判案）。
# 料面=docs/*经验库/条目/*.md 正本直查（检索物料.tsv=gitignored 再生物
# 不到 SG——grep 正本哪都齐不依赖生成件）。fail-open：败=吐空静默退。
# O-60800 二阶段同族扩展（analog-organ canonical §4 触点①）：stage-1
# 词面命中→收集命中件 mech slug→stage-2 拉同 slug 非命中件入 TOP8
# 尾槽（标「类推」前缀+conf 级）——防刷屏=同帽共享：TOP8 总帽不变、
# 主命中优先、类推槽 ≤2 位；无 mech 命中=零槽零噪（benny 沉默律）。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd -- "$SCRIPT_DIR/../.." && pwd)

# -w "<空格分词>"：召回键直取给词（审计臂按域喂词——跳过未决升件查询,
# 打分/TOP8 件面同构）；缺省=未决升件词面命中原径。
WORDS=""
MODE=pending
if [ "${1:-}" = "-w" ]; then
	WORDS=${2:-}
	MODE=words
fi

if [ -n "$WORDS" ]; then
	TOKENS=$(printf '%s\n' "$WORDS" | tr ' ' '\n' | grep -vE '^$' | sort -u)
else
	ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
	DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
	[ -n "$DSN" ] || exit 0

	# 未决升件面（dispatch 同口径 7d 窗）：scope/class=原子召回键（| 分列
	# 直取——scope 词即条目 keywords 钦定域）；note 只抽 ascii 域词不整句
	# 切（中文分词不进 grep 径——中文召回键由 class 原子词承担）。
	UNRES="SELECT e.esc_scope s,COALESCE(e.esc_class,'') c,COALESCE(e.note,'') n
		FROM ops_event e
		WHERE e.event='升件' AND e.ts>now()-interval '7 days'
		  AND NOT EXISTS (SELECT 1 FROM ops_event x WHERE x.ts>e.ts
		    AND x.note ~ ('升件#'||e.id::text||'([^0-9]|\$)'))"
	ROWS=$(psql "$DSN" -qAt -c "$UNRES" 2>/dev/null)
	[ -n "$ROWS" ] || exit 0
	TOKENS=$({
		printf '%s\n' "$ROWS" | awk -F'|' '{print $1; print $2}'
		printf '%s\n' "$ROWS" | cut -d'|' -f3 | grep -oE '[a-zA-Z][a-zA-Z0-9_]{2,}'
	} | tr ' ' '\n' | grep -vE '^$' | sort -u)
fi
[ -n "$TOKENS" ] || exit 0

# 打分：件=一条目,分=命中 token 数（frontmatter keywords/id/summary+
# 正文同查——词面命中即分）。TOP8 封顶=注入预算闸防 prompt 淹没主务。
HITS=$(for lib in 工程经验库 经济经验库; do
	DIR="$REPO/docs/$lib/条目"
	[ -d "$DIR" ] || continue
	while IFS= read -r tok; do
		grep -l -F "$tok" "$DIR"/*.md 2>/dev/null
	done <<<"$TOKENS"
done | sort | uniq -c | sort -rn)
[ -n "$HITS" ] || exit 0

disp_of() { # $1=条目文件 → summary 行截 60 字符，缺→首个 ## 标题
	local d
	d=$(grep -m1 -oE '^summary: .*' "$1" | sed -E 's/^summary: //;s/ *$//;s/^(.{60}).*/\1…/')
	[ -n "$d" ] || d=$(grep -m1 -oE '^## .*' "$1" | sed -E 's/^## //;s/^(.{60}).*/\1…/')
	printf '%s' "$d"
}

# ── stage-2：mech 同族扩展（canonical §4 触点①——扩展不替换现役命中）──
# mech 册=eng 库 frontmatter mech: 键直扫（索引.md mech 列同源再生物；
# econ 库 schema 无 mech 面不入册）。候选=同 slug∧非 stage-1 命中件，
# 按共享 slug 数降序、路径升序定序；帽=类推槽 ≤2 位。
ENG_DIR="$REPO/docs/工程经验库/条目"
MECHT=""
if [ -d "$ENG_DIR" ]; then
	MECHT=$(awk '
		FNR==1 { c=0 }
		$0=="---" { c++; next }
		c==1 && $0 ~ /^mech:[ \t]*\[/ {
			line=$0
			sub(/^mech:[ \t]*\[[ \t]*/, "", line)
			sub(/\][ \t]*$/, "", line)
			gsub(/[",]/, " ", line)
			n=split(line, a, /[ \t]+/)
			for (i=1; i<=n; i++)
				if (a[i] ~ /^mech#/) print a[i] "\t" FILENAME
		}
	' "$ENG_DIR"/*.md 2>/dev/null)
fi

ANALOG_LINES=""
if [ -n "$MECHT" ]; then
	HITFILES=$(printf '%s\n' "$HITS" | awk '{print $2}' | sort -u)
	# 命中件→slug 集（uniq -c 行 $2=路径；MECHT 行=slug⇥file）
	HITSLUGS=$(printf '%s\n' "$MECHT" | awk -F'\t' -v hit="$(printf '%s\n' "$HITFILES" | paste -sd' ' -)" '
		BEGIN{n=split(hit,h," ");for(i=1;i<=n;i++)H[h[i]]=1}
		$2 in H {print $1}' | sort -u)
	if [ -n "$HITSLUGS" ]; then
		export RF_HITFILES="$(printf '%s\n' "$HITFILES" | paste -sd' ' -)"
		export RF_HITSLUGS="$(printf '%s\n' "$HITSLUGS" | paste -sd' ' -)"
		# 候选=file×匹配 slug 数（去 stage-1 命中件），降序定序取 ≤2
		CANDS=$(printf '%s\n' "$MECHT" | awk -F'\t' '
			BEGIN{
				n=split(ENVIRON["RF_HITFILES"],hf," ");for(i=1;i<=n;i++)hit[hf[i]]=1
				n=split(ENVIRON["RF_HITSLUGS"],sl," ");for(i=1;i<=n;i++)want[sl[i]]=1
			}
			want[$1] && !($2 in hit) { c[$2]++ }
			END{ for(f in c) print c[f] "\t" f }' | sort -k1,1rn -k2,2 | head -2)
		ANALOG_N=$(printf '%s\n' "$CANDS" | grep -c .)
		while IFS=$'\t' read -r _cn cf; do
			[ -n "$cf" ] || continue
			cslugs=$(printf '%s\n' "$MECHT" | awk -F'\t' -v f="$cf" -v sl="$RF_HITSLUGS" '
				BEGIN{n=split(sl,S," ");for(i=1;i<=n;i++)w[S[i]]=1}
				$2==f && w[$1]{print $1}' | paste -sd, -)
			id=$(basename "$cf" .md)
			disp=$(disp_of "$cf")
			lib=$(basename "$(dirname "$(dirname "$cf")")")
			ANALOG_LINES="$ANALOG_LINES- 类推[conf=hi][$cslugs] $lib:$id — $disp（$cf）
"
		done <<<"$CANDS"
	fi
fi
ANALOG_N=${ANALOG_N:-0}

# 主命中占前 8-类推槽 位（类推槽=尾槽 ≤2——同帽共享防刷屏）
MAIN_N=$((8 - ANALOG_N))
printf '%s\n' "$HITS" | head -"$MAIN_N" | while read -r n f; do
	id=$(basename "$f" .md)
	disp=$(disp_of "$f")
	lib=$(basename "$(dirname "$(dirname "$f")")")
	printf -- "- %s:%s — %s（%s，命中 %d 词）\n" "$lib" "$id" "$disp" "$f" "$n"
done
[ -n "$ANALOG_LINES" ] && printf '%s' "$ANALOG_LINES"

# 质量账埋点（canonical §7 停损判据「类推槽命中→会话实际引用」率读源）：
# analog 注入非零才落行——零槽零账（benny 沉默律同）；引用侧=收口/
# 处置行引条目 id 机查，rate=被引注入/总注入。写败不阻吐出（fail-open）。
if [ "$ANALOG_N" -gt 0 ]; then
	ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
	ADS=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
	if [ -n "$ADS" ]; then
		ANOTE="src=$MODE hits=$(printf '%s\n' "$HITFILES" | grep -c .) analog=$(printf '%s\n' "$CANDS" | cut -f2 | while read -r af; do basename "$af" .md; done | paste -sd, -)"
		printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES(:'seat','量表','analog_recall',:'note')" \
			| psql "$ADS" -qAt -v seat="${COG_SEAT_MACHINE:-唤知机}" -v note="$ANOTE" >/dev/null 2>&1 || true # tolerate: 账行写败=质量面缺口非闸面
	fi
fi

# O-60770 双料面第二库（dream-organ canonical §3 Tier-1 钦定）——KB=长记性
# 判例（只增不朽）；dream_card=中期情景记忆（工作状态/未决谱/域动态,
# 可腐烂）。同一 token 面同打分器,TOP4 封顶；stale=asof+hz<now 降权标注
# 不删（回忆老化非焚毁——canonical §2 钦定词）。
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DDSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DDSN" ] || exit 0
# 各 scope 最新卡集（60d 窗 60 卡封顶——latest-per-scope wins 读面钦定）
CARDS=$(psql "$DDSN" -qAt -F'|' <<'SQL' 2>/dev/null
SELECT id, note FROM (
	SELECT DISTINCT ON (substring(note from 'scope=([^ ]+)')) id, ts, note
	FROM ops_event
	WHERE ticket='dream_card' AND ts>now()-interval '60 days'
	ORDER BY substring(note from 'scope=([^ ]+)'), id DESC
) c ORDER BY ts DESC LIMIT 60
SQL
)
[ -n "$CARDS" ] || exit 0
NOW_E=$(date +%s)
printf '%s\n' "$CARDS" | while IFS='|' read -r cid note; do
	hits=0
	while IFS= read -r tok; do
		printf '%s' "$note" | grep -qF "$tok" && hits=$((hits+1))
	done <<<"$TOKENS"
	[ "$hits" -gt 0 ] && printf '%s\t%s\t%s\n' "$hits" "$cid" "$note"
done | sort -rn | head -4 | while IFS=$'\t' read -r hits cid note; do
	scope=$(printf '%s' "$note" | grep -oE 'scope=[^ ]*' | head -1 | cut -d= -f2)
	rev=$(printf '%s' "$note" | grep -oE 'rev=[0-9]+' | head -1 | cut -d= -f2)
	hz=$(printf '%s' "$note" | grep -oE 'hz=[^ ]*' | head -1 | cut -d= -f2)
	asof=$(printf '%s' "$note" | grep -oE 'asof=[^ ]* [0-9:]+' | head -1 | sed 's/asof=//')
	st=$(printf '%s' "$note" | grep -oE 'st=[^ ]*' | head -1 | cut -d= -f2- | cut -c1-70 | tr '_' ' ')
	conf=$(printf '%s' "$note" | grep -oE 'conf=[a-z]+' | head -1 | cut -d= -f2)
	evn=$(printf '%s' "$note" | grep -oE 'ev=[^ ]*' | head -1 | tr ',' '\n' | grep -c '#')
	# stale 判=asof+hz<now（hz=inf 永不陈；读面降权非删除）
	stale=fresh
	case "$hz" in
		inf) ;;
		*h) _a=$(date -d "$asof" +%s 2>/dev/null || echo 0)
		    [ "$((_a + ${hz%h} * 3600))" -lt "$NOW_E" ] && stale=stale ;;
		*d) _a=$(date -d "$asof" +%s 2>/dev/null || echo 0)
		    [ "$((_a + ${hz%d} * 86400))" -lt "$NOW_E" ] && stale=stale ;;
	esac
	mark=""; [ "$stale" = stale ] && mark="【stale 降权——判词前对拍原行】"
	printf -- "- dream_card#%s %s rev%s %s（%s · conf=%s · ev=%s证 · 命中%d词）%s\n" \
		"$cid" "$scope" "$rev" "$st" "$stale" "$conf" "$evn" "$hits" "$mark"
done
