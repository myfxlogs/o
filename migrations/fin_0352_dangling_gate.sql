-- depends_on: fin_0351_directive_gate.sql
-- fin_0352_dangling_gate.sql —— 工单O-70330 销票免疫闸簿记面：
--   病灶实证（O-62622 假闭环）：施工收口 sha=4a6f3b61 在 git 在账
--   但 dangling 在 master 祖先链外——desk 仍销票 closed，产物 292
--   行 digest 从未落仓=交付物蒸发（私有记忆禁单存同构）。销票≠
--   落地——票生命周期终态=产物落 master 非事件行闭合。
--   ①ops_esc_valence 双类惧值登记：dangling_fakeclose=90（已销票
--     收口据 sha 不在 master 祖先∥patch∥票锚∥内容等价四径皆否=交付物蒸发面，
--     惧值高）、dangling_inflight=55（open 票据 sha 不在 master
--     超 24h 在飞件——正常 landq 管道窗内不报）。
--   ②fin_surface_lifecycle ops_ticket_desk 终态径补销票免疫闸/
--     dangling 探登记（hunger.ProbeDeskLandBeat 宿主拍内执行——
--     desklifebeat land_queue 拍，git 面仅宿主在场）。
--   机检本体=internal/portfolio/hunger/desklife_dangling.go（无
--   schema 变更——act/视图面零动，闸=复开 act+升件行 append-only）。

BEGIN;

INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('dangling_fakeclose',90,'dangling交付假闭环——已销票收口据sha不在master祖先链∧无patch等价=交付物蒸发面（工单O-70330销票免疫闸）'),
  ('dangling_inflight',55,'dangling交付在飞——收口据sha不在master祖先链∧无patch等价超24h（工单O-70330销票免疫闸）')
ON CONFLICT (esc_key) DO UPDATE SET weight=EXCLUDED.weight, note=EXCLUDED.note;

UPDATE fin_surface_lifecycle SET consumer_ref='CLOSESET+desklife+dispatch(desk/pool/adjudication 三层消费)+dangling销票免疫闸',
  terminal_path='land_queue.sh 落成自动销+hunger.ProbeDeskLifecycle(交付实据/落定事实/非码回执/前提死亡销+明杀分级+认领死线回收簿记+裁决逾期升件)+desklifebeat宿主拍(dangling销票闸/在飞探——销票≠落地：收口据sha须在master祖先链∥patch等价否则拒销+升件)'
WHERE surface='ops_ticket_desk';

COMMIT;
