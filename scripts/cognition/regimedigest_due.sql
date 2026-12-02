-- regimedigest_due.sql —— 体制读数到期判据单源件（工单#57728）。
-- 注：本件注释禁载到期标件 ticket 名两个字面（regime+'_'+due 拼形）
-- ——桩测日志 grep 以该词面为键，注释污染=案②假红（实证一次）。
-- 被 regimedigest.sh cat 读入走 psql -c；regimedigest_test.sh 沙箱 PG
-- 跑本件 verbatim 验语义（真件非复制件——drift 结构性不可能）。
-- 输出形：flag|fp（flag=1 到期应标件）。
-- 指纹比对粒度契：digest 契约 evid 只嵌 fp 前 8 位（regime_prompt.md），
-- 故比对须 left(fp.h,8) 对齐提取粒度——32 位对 8 位=恒不等假火母。
WITH lastd AS (
  SELECT ts,note FROM ops_event WHERE event='量表' AND ticket='regime_digest'
  ORDER BY id DESC LIMIT 1
), fp AS (
  SELECT md5(concat_ws('|',
    (SELECT string_agg(k.inst_id||'='||round(k.c::numeric,4)::text,',' ORDER BY k.inst_id)
     FROM (SELECT DISTINCT ON (inst_id) inst_id,c FROM md_klines
           WHERE venue='okx' AND bar='1D' AND confirm=true
             AND inst_id IN ('BTC-USDT-SWAP','ETH-USDT-SWAP','SOL-USDT-SWAP')
           ORDER BY inst_id, ts DESC) k),
    (SELECT COALESCE(round(avg(funding_rate)::numeric,8)::text,'null') FROM md_funding
     WHERE venue='okx' AND ts>now()-interval '7 days'
       AND inst_id IN ('BTC-USDT-SWAP','ETH-USDT-SWAP'))
  )) h
)
SELECT CASE WHEN lastd.ts IS NULL THEN 1
  WHEN extract(epoch from now()-lastd.ts)>43200 THEN 1
  WHEN left(fp.h,8) IS DISTINCT FROM (regexp_match(lastd.note,'fp:([0-9a-f]{6,32})'))[1]
       AND extract(epoch from now()-lastd.ts)>7200 THEN 1
  ELSE 0 END||'|'||fp.h
FROM fp LEFT JOIN lastd ON true
