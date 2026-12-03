-- fin_0313_cmc_conditional.sql —— O-54615 WriteDesk 条件单面：
--   trigger_price/expires_at 两列+armed 枚举扩态+监控拍距键种子。
--   状态机扩：armed→submitted→confirmed|failed|ambiguous（现成尾链）
--            armed→cancelled（人工 POST /write/cancel 唯一径）
--            armed→expired（expires_at 到点未触发落账不执行）；
--   armed 期同向唯一（instrument 钉死 X-AFQUL→direction+mode 同向唯一约束
--   语义由执行件 enforcement——部分唯一索引同效,direction+mode 两键位）。
--
-- depends_on: fin_0312_cmc_write_intent.sql
--   （fin_cmc_write_intent 表体在册前提——迁移链序钦定,domain.tsv
--   fin 域同册无需新登）。
ALTER TABLE fin_cmc_write_intent
    ADD COLUMN IF NOT EXISTS trigger_price double precision,
    ADD COLUMN IF NOT EXISTS expires_at    timestamptz;
COMMENT ON COLUMN fin_cmc_write_intent.trigger_price IS
    'O-54615 条件单触发价（NULL=市价即执行——armed 态触发语义:open(Sell)=bid≥价,close(Buy)=ask≤价）';
COMMENT ON COLUMN fin_cmc_write_intent.expires_at IS
    'O-54615 armed 有效期（缺省 intent 落账时 now()+24h——到点未触发=expired 不执行）';

-- armed 唯一约束：同向（direction+mode）armed 至多一行——armed 期锁同
-- instrument（品种钉死单品种→direction+mode 即同向语义）;重复 armed 拒。
-- mig-rehearsal-ok: armed 态=本迁移新枚举存量零行——部分唯一索引
--   不可能撞存量违例（fin_0264 新表同型先例）。
CREATE UNIQUE INDEX IF NOT EXISTS fin_cmc_write_intent_armed_uniq
    ON fin_cmc_write_intent (direction, mode) WHERE state='armed';
-- 监控扫表面（armed 集小——部分索引免全表扫）。
CREATE INDEX IF NOT EXISTS fin_cmc_write_intent_armed_idx
    ON fin_cmc_write_intent (expires_at) WHERE state='armed';

-- 监控拍距键（dm 域——可 30~60s 调;执行件缺省 45s 兜底不虚构）。
INSERT INTO app_config(key,value) VALUES ('cmc.write.trigger_interval_sec','"45"')
ON CONFLICT(key) DO NOTHING;
