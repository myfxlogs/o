-- depends_on: fin_0362_pipe_lifecycle_mv.sql
-- fin_0364_manual_recon_close_sem.sql —— O-80847 manual_recon 销案语义根修：
--   attributed 自动闭案是探测席机器恢复/归因自闭行，不是自由叙事「记事」。
--   ops_esc_pending 销判闭集自 fin_0307 起=event IN ('处置','恢复')；
--   「恢复」此前为矩阵外宽容事件，本迁入册收窄到既有唯一生产写面
--   seat='探测席'∧note 前缀「升件#」——白名单对齐消费面，异席/无引证
--   恢复行自此 loud 拒，防叙事词再造销案假象。
--   码面同修 internal/ledger：attributed 改写 event='恢复'；历史「记事」
--   引用不作闭案凭据，sweep 重访补有效恢复行（append-only 不改旧账）。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('恢复','探测席','升件#%','O-80847 机器恢复/归因自闭行唯一生产写面——ops_esc_pending fin_0307 销判闭集消费；feed_esc 恢复行与 manual_recon attributed 自闭行同为探测席引升件#id形')
ON CONFLICT (event,seat) DO NOTHING;
