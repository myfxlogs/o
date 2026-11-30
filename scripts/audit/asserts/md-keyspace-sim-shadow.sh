#!/usr/bin/env bash
# md-keyspace-sim-shadow.sh —— 审计/演习面 升件 RED：
#   演习夹具在产线表播种 venue='sim' 行——md_ticks(6 写址,ts=now()
#   +pxOf 合成价挂真 inst_id 键)、md_dcd_product(product_id='sim:'名空间)。
#   先例修法=selfaware_beat.go:24/legset markpx/check.go 等已在读者
#   谓词钉 venue<>'sim'(工程经验库 simdrill-fixture-keyspace-shadow-
#   prod-read 判例)。本断言钉不变量:产线 SELECT 读夹具影表必须显式
#   携带键域谓词——md_ticks 须含 venue 词,md_dcd_product 须含 venue
#   或 product_id 词(名空间键寻址=设计隔离)。
#   违例后果实证:①projector mirrorStaleSince(tsops.go) max(ts) 无
#   venue 过滤——钻窗内 sim tick 把「SG 镜像断流」探针钉成 fresh=
#   告警遮蔽(镜像死而探针盲,日拍 cron 窗内每发必中);②grammar basis
#   15min JOIN 面/price_alert DISTINCT-ON/stalewatch 3min 新鲜计数等
#   无 venue 过滤——sim tick 携 pxOf 合成价(100~10000 散列价)挂真
#   inst_id 键在钻窗内冒充真值被选中=信号面假数据/死讯遮蔽。
#   retire defer 只保证「演习毕清」,不保证「演习中不可见」——钻窗=
#   每日真实暴露窗。
# 判法:逐文件扫 FROM md_ticks|md_dcd_product 读点(排 INSERT/DELETE/
# simdrill 夹具件),截取该查询成员文本(到 UNION/下一 FROM 表/`)`/
# 串字面终界止,JOIN-ON 不截——其后 WHERE 仍谓词本表;上溯 3 行纳
# venue 列在 SELECT 表内的镜像忠拷件),成员内须现键域谓词词。
# 修后自绿:补 venue<>'sim' 谓词或登记显式豁免。
set -u
cd "$(git rev-parse --show-toplevel)"
bad=0
for f in $(grep -rln "FROM \(md_ticks\|md_dcd_product\)" --include="*.go" internal/ cmd/ tools/ | grep -v _test | grep -v "internal/trading/simdrill/"); do
  awk -v file="$f" '
    /FROM (md_ticks|md_dcd_product)/ {
      if ($0 ~ /DELETE FROM|INSERT INTO/) next
      fromNR = NR
      tbl = ($0 ~ /md_dcd_product/) ? "md_dcd_product" : "md_ticks"
      # 成员文本=本行+上溯3行(纳 SELECT 列表面 venue 词=镜像忠拷/键域列)
      member = ""; for (i=NR-3;i<NR;i++) if (i>0) member = member " " buf[i]
      member = member " " $0
      # 前向续扫至 UNION/下一 FROM 表/`)` 派生表闭/串字面终——JOIN-ON 不截
      n=0
      while (n<6 && (getline nxt) > 0) {
        if (nxt ~ /UNION|FROM [a-z_]/ || nxt ~ /^[ \t]*\)/ || nxt ~ /`/) {
          sub(/(UNION|FROM [a-z_]).*/,"",nxt); member=member" "nxt; break
        }
        member = member " " nxt; n++
      }
      ok = (tbl=="md_dcd_product") ? (member ~ /venue|product_id/) : (member ~ /venue/)
      if (!ok) { printf "%s:%d %s 读成员无键域谓词: %s\n", file, fromNR, tbl, substr(member,length(member)-150); bad=1 }
    }
    { buf[NR]=$0 }
    END { exit bad }
  ' "$f" || bad=1
done
if [ "$bad" = 0 ]; then echo "GREEN: 夹具影表全读点带键域谓词"; else echo "RED: 产线 venue 盲读面——sim 夹具行可冒充真值"; fi
exit "$bad"
