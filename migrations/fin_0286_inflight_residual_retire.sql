-- fin_0286 O-49025 豁免族撤档——venue 可见差 in-flight 搬移族退役。
-- 业主簿记正确律 2026-11-29：venue 可见的钱动→账本当拍记；venue 可见的
-- 差→禁挂豁免/残差/在飞任何名；豁免唯一活口=venue 不可见残差。
--
-- 逐行读 reason 判（spec「禁整表清」）：下列行定性均=venue 侧桶读变动
-- 未簿——earn→funding→trading 阶梯赎回链在飞段（#66-#72+#75 同构：
-- #75 earn_residual_gap resolver 行 reason 自载「阶梯赎回链在飞资金
-- 瞬出全读面分量」=同族 venue 可见瞬态差）+trading 户同构 venue churn
-- 未簿漂残差族（#61-#63/#65——网格 churn venue 侧净增未簿滞差+mtm 拍漂，
-- venue542.76 vs账528.58 类 venue 可见差非费基尘）。搬移腿发起时簿记
-- （bucket_mirror acct_transfer 当拍腿，reconAccounts 镜像段）落地后
-- 三桶账本净=venue 实读，豁免成死重——state→superseded 机读态显式落
-- （fin_0281 residual_state 先例：expires_at 同步归零双保险）。
--
-- 保留面（venue 不可见残差/异族——逐行 reason 判不沾）：
--   #4-#15 spot 腿费基口径尘族（费基尘=venue 不可见残差 spec 钦定保留；
--     #8/#14/#15 reason 自载「同#6-#11同源」费基族续报）；
--   #13/#19 resolver=earn_accrual_gap 应计时基差跟踪型（earnings 应计
--     vs amt 读面构性时基差=读面不可见构性差，非桶搬移族）；
--   #16/#17/#25/#31/#39 BTC 域、#27-#29 NFT 域、#30/#39 dcd 户、#35-#54
--   qty: 币量尘差族、#3 CORE 尘、#12 幻影币残差（非费基但非同构搬移族
--   ——reason 定性幻影存货簿记工单#21723 在案）、#57 xmglobal/#64 exness
--   异 venue 行——全不动。
UPDATE fin_known_residual SET state='superseded', expires_at=now(),
  reason=reason||'｜作废判词:O-49025——搬移腿发起时簿记落地(bucket_mirror acct_transfer当拍腿),venue可见差豁免按业主簿记正确律2026-11-29撤'
WHERE id IN (61,62,63,65,66,67,68,69,70,71,72,75);
