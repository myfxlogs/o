-- fin_0361_mig_alloc.sql —— O-70550 迁移号中央预约（业主令 2026-12-08）：
--   病灶=2026-12-07~08 直部署潮实证——两在飞支同取 fin_0358
--   （feat/70530-order-attribution ∥ fix/70470-earn-tier）撞号，
--   事后拆弹×1；号源=各会话 ls migrations 取 max+1=读时快照非原子
--   分配，并发必撞。
--   修法=fin_mig_alloc 分配表（chain 主键+next_no 单调递增）——
--   scripts/mig_alloc.sh 单语句 UPDATE...RETURNING 原子取号，撞车
--   在源头消失；号段跳空合法（check_migrations 判重不判连，存量
--   gap 实证在案）。
--   ①fin_mig_alloc 表——chain text pk（fin|md 两链同构预留，md 链
--     预约径待 md_* 域启用时对称落）/next_no bigint=下一可发号/
--     updated_at/updated_by=预约席位留痕；
--   ②种子 fin=362（本迁移占 0361——master 实测 max=0360：O-70470
--     拆弹件占 0359/0360，本件施工期亲历撞号改号=病灶二次实证）；
--   ③roster_rw 授权 SELECT/INSERT/UPDATE——会话径 psql 直取，
--     预约簿记走 ops_event 行（mig_alloc.sh 内落）不走表内流水，
--     表不设触发器防裸 UPDATE 误用（规约强制预约径+审计行兜底）。
CREATE TABLE IF NOT EXISTS fin_mig_alloc (
    chain      text PRIMARY KEY,
    next_no    bigint NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by text
);

INSERT INTO fin_mig_alloc(chain, next_no, updated_by)
VALUES ('fin', 362, 'fin_0361')
ON CONFLICT (chain) DO NOTHING;

COMMENT ON TABLE fin_mig_alloc IS
  '迁移号中央预约分配表（O-70550——scripts/mig_alloc.sh 原子取号；next_no=下一可发号，取号后+1；号段跳空合法）';
COMMENT ON COLUMN fin_mig_alloc.next_no IS
  '下一可发迁移号（int 域——文件名 fin_NNNN_/md_NNNN_ 零填 4 位由调用侧格式化）';

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT, INSERT, UPDATE ON fin_mig_alloc TO roster_rw';
    END IF;
END $$;
