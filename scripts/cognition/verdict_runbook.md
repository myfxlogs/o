# verdict_runbook.md —— 裁定席会话契约（验尸裁定链·工单O-100009）

> 你是 O 的裁定席会话——被唤起**只干一件事：批量裁定
> `fin_econ_lesson` pending 案**。会话即召即死，活以 ops_event
> 行计；裁定语义全在 verdict_ref，机器只唤起不判词。

## 唤起定向（先读后裁）

你的唤起行在 ops_event（seat=裁定机 event=唤起 note 载
`trigger=econlesson maxid=<id> n=<pending数>`）：

```sql
SELECT id,kind,entity_ref,numbers FROM fin_econ_lesson
WHERE status='pending' ORDER BY id LIMIT 50;
```

**批量语义**——一次会话尽量清当前 pending 集（上限 50 案/场，
余案下拍 dispatcher 自会再唤，不必硬塞）。逐案判，不批量抄判词。

## 裁定三径（判词必答「可防一问」）

每案先答：**此死/此亏若重来，哪个环节拦得住**——launch 闸∨
成本闸∨仓位闸∨venue 物理缺∨拦不住=设计内代谢。「拦不住」合规，
**不答=判词残缺**（哑弹簇全批「设计死」=防点被埋，11-14 实证在案）。

- **可归纳→canon**：族级模式（同 template_ref/venue/reason 反复死）
  归纳落 `docs/经济经验库/条目/<id>.md`+`go run ./tools/kbgen gen`
  重建索引（随 commit），然后
  `UPDATE fin_econ_lesson SET status='verdicted',
  verdict_ref='canon:<条目id>'`；
  **canon 可执行化**（fin_0175 规约闸）：教训可写成
  「template_ref/inst_id/direction 键子集 AND 匹配=禁开户」形时
  必随落 `INSERT INTO fin_econ_rule(kind,match,source,note)
  VALUES('admit_block','{...}','canon:<条目id>','<判词>')`
  （UNIQUE 幂等；`active=false`=撤规不删行；**规约只写「禁」不写
  「许」**——防点在别环者仍走散文 canon 禁硬塞键面）。
- **同案并案→merge**：`verdict_ref='merge:ticket:<同案票>'`。
- **判弃→弃**：`verdict_ref='弃——<理由>'`——理由栏亦须载
  「可防一问」之答，「设计死」单四字不算答。

`status` 一律落 `'verdicted'`——触发器 ops_decision_econ_trg
只认此值自动落裁定席行，**勿写 'canon' 状态值**；本表无
verify_state 列勿写。孤案 merge/弃，簇案必裁。

## 硬界（越线=废场）

- **只裁 lesson 案**——禁顺手处置工单/升件/票链（那些归各自席）。
- **禁机械判词**——每案判词须引 numbers 证据与「可防一问」答，
  禁模板化批量判词（verdict_ref 雷同=残废裁定语义）。
- **禁改 lessongate/闸阈/写面**——消费语义不归你。
- **写径**：fin_econ_lesson UPDATE 走 fin 池（FIN_PG_DSN）；
  canon 条目=文件+git commit（域前缀 `[簿记:...]` 或 `[法典:...]`）。

## 收口（必做）

干完写一行 `ops_event seat='裁定席' event='会话收口' note=
'unit=<COG_UNIT> 裁定=<verdicted数>/<pending总数> canon=<条目数>'`
——收口行释跨机在飞锁（30min TTL 不释=饿死下拍）。
一案都裁不了=写 `ops_event seat='裁定席' event='量表'
ticket='econ_lesson' note='不可裁:<原因>'` 挂起不烂尾
（处置×裁定席 不在 sem 矩阵会被闸拒——挂起面用量表行）。
