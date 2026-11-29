-- 0281 fin_known_residual 作废态显式化（O-46777 件②——账面清洁两件套）：
-- 病灶：O-33206/O-36422/O-37868/O-36327 四代「作废判词」退役行与活残差
--   同表混读——sum/count 直读（无 expires_at 谓词的口径面）把 ~$37.7k
--   跟踪保留行算进活残头条（实测 66 行合计 $41,865.93 vs 活残 $3,881.84，
--   虚高 ~20×——业主读 $41.8k 实读数）。作废行=O-33206 钦定跟踪义务
--   禁删保留，但须有机读态出聚合计径。
-- 修法=spec 候选A（语义最正）：state 列两态 'active'/'superseded'——
--   superseded=语义终态（判词退役，与 expires_at 自然寿元正交：
--   expired-active=到期待复燃可再入，superseded=判词死刑永不复活）；
--   回填谓词=reason 含「作废判词」标记（四代判词同记号——fin_0244/
--   0247/0250 迁移+rebase.go⑦ 现行写径全覆）；此后 supersede 写径
--   （rebase.go⑦）同步落 state='superseded' 不再只靠文案记号。
--   读面口径统一：有效豁免行=state='active' AND expires_at>now()。
ALTER TABLE fin_known_residual ADD COLUMN IF NOT EXISTS state text NOT NULL DEFAULT 'active';

UPDATE fin_known_residual SET state='superseded'
	WHERE state='active' AND reason LIKE '%作废判词%';

ALTER TABLE fin_known_residual ADD CONSTRAINT fin_known_residual_state_chk
	CHECK (state IN ('active','superseded')) NOT VALID;
ALTER TABLE fin_known_residual VALIDATE CONSTRAINT fin_known_residual_state_chk;

COMMENT ON COLUMN fin_known_residual.state IS
	'豁免册语义态（O-46777）：active=有效/到期待复燃，superseded=作废判词退役行（禁删=O-33206跟踪义务，出聚合计径——读面谓词 state=''active'' AND expires_at>now()）';
