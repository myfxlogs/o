#!/bin/bash
# land_backlog_watch.sh —— Land积压守望（编制宪章§守望纪律）
# 判据: 收口sha在origin/master祖先链=落地(终态与路径无关);
# 未落地票龄>2h=COS升件。报完即退,15min cron拍或手动。
cd /opt/o || exit 2
git fetch origin -q 2>/dev/null
ssh sg "docker exec -i o-postgres psql -U o -d o -qAt" 2>/dev/null <<'SQL' | while IFS='|' read -r ticket id sha ageh; do
WITH r AS (
  SELECT DISTINCT ON (ticket) ticket, id, substring(note from 'sha=([0-9a-f]{40})') sha,
    round(extract(epoch from now()-ts)/3600.0,1) ageh
  FROM ops_event WHERE event='施工收口' AND ts>now()-interval '48 hours'
    AND ticket ~ '^O-[0-9]+$' ORDER BY ticket, id DESC
) SELECT ticket||'|'||id||'|'||COALESCE(sha,'')||'|'||ageh FROM r ORDER BY id DESC LIMIT 12;
SQL
  [ -n "$sha" ] || continue
  grep -q "^$ticket|" /opt/o-research/etc/landed_confirmed.txt 2>/dev/null && continue
  if git merge-base --is-ancestor "$sha" origin/master 2>/dev/null \
    || [ -z "$(git cherry origin/master "$sha" 2>/dev/null | grep '^+')" ]; then
    echo "落地OK $ticket (${ageh}h)"
  else
    small=$(echo "$ageh < 2" | bc -l 2>/dev/null)
    if [ "$small" = "1" ]; then echo "排队 $ticket ${ageh}h";
    else echo "滞留!! $ticket ${ageh}h sha=${sha:0:9}"; fi
  fi
done
