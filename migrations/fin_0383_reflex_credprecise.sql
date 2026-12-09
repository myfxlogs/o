-- depends_on: fin_0382_econ_digest_state.sql
-- O-71090 急诊反射密钥泄误判+kill_switch 冒名根修（ops_event#98606 实锤：
-- #98291=MT5 DNS/connect 缺凭据、#98324=OKX 私流断流排查提示——note 载
-- 「凭据」运维词非泄露证据；旧判据 note ~* '(api_key|secret|...|凭据|密钥|
-- 私钥)' ≥2/30min 把运维词当泄面信号，#98325 误触 risk.kill_switch，
-- guard 续平径再以 dd_30d 冒名全平——双病灶同案）。
-- ①密钥泄弧 trigger_sql 收窄=venue 侧凭据拒绝指纹（实证指纹族：binance
--   -2014/-2015、OKX sCode 50119-50122、Invalid API-key/signature/
--   OKX-ACCESS 头、auth failed/unauthorized、中鉴权失败词）——缺凭据/
--   connect/断流/「查凭据」运维词结构性出局（裸词族匹配废除）；判据
--   本体仍在册行迁移审查面，阈值 30min≥2 不变（保守向）。
-- ②revive_path 全弧机读化=scripts/reflex_revive.sh（复审证据行前置+
--   「急诊反射复活」审计行强制；密钥泄误触判免业主轮换凭据——spec③）。
-- ③guard.postmortem.known_triggers 补 kill_switch_flatten——ddResume
--   归因修正后非 dd 源落闸续平的新判据词（check_trigger_vocab 对拍面）。

UPDATE fin_reflex_arc SET
 trigger_desc='venue 侧凭据拒绝指纹升件 30min≥2=泄面信号爆发（Invalid API-key/signature、OKX-ACCESS 头、-2014/-2015、sCode 50119-50122、auth failed、签名/认证失败词——缺凭据/connect/断流/查凭据运维词不计）',
 trigger_sql='(SELECT count(*) FROM ops_event WHERE event=''升件'' AND ts>now()-interval ''30 minutes'' AND note ~* ''invalid[ _-]?(api[ _-]?key|signature|credentials|account|token)|signature[ _-]?(is[ _-]?)?invalid|invalid[ _-]?okx-access|authentication[ _-]?failed|authorization[ _-]?failed|unauthorized|\m50(119|120|121|122)\M|(^|[^0-9])-201[45]([^0-9]|$)|签名[^。；]{0,8}(失败|错误|不匹配)|(认证|鉴权|授权)失败|密码错误|口令错误|(凭据|密钥|私钥)[^。；]{0,12}(拒|吊销|禁用|失效)|(api[ _-]?key|secret|passphrase|private[ _-]?key)[^a-z0-9]{0,15}(invalid|disabled|revoked|deactivated|denied|reject)'') >= 2',
 revive_path='scripts/reflex_revive.sh 密钥泄 <verdict:real|false> <复审证据ops_event_id> [--rootfix <轮换证据>]——复审席判复机读径（复审证据行前置+急诊反射复活审计行强制；误触判免业主轮换凭据）'
WHERE bleed='密钥泄';

UPDATE fin_reflex_arc SET revive_path='scripts/reflex_revive.sh '||bleed||' <verdict:real|false> <复审证据ops_event_id> [--rootfix <根因处置证据>]——复审席判复机读径（复审证据行前置+急诊反射复活审计行强制）'
WHERE bleed<>'密钥泄';

UPDATE app_config SET value = value || '"kill_switch_flatten"'::jsonb
WHERE key='guard.postmortem.known_triggers'
AND NOT (value @> '"kill_switch_flatten"'::jsonb);
