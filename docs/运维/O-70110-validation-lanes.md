# O-70110 验证吞吐根修——车道/分级/画像/量表设计账

业主令 2026-12-06「转得太慢销不及全积压」。病案实证（票面）：
check_all 串行锁 30-40min/票、理论上限 ~41/日实测 10-15/日、
单锁 16PID 争抢+6 并发在跑、工人等锁烧死 session 预算。

## 现状取证结论（spec①「哪些真互斥哪些假互斥」）

| 资源 | 真互斥？ | 证据/隔离件 |
|---|---|---|
| go test CPU/内存 | 部分 | N 槽信号量限并发（O-69600 件②，本票升 config 可调） |
| testdb | 真互斥但已池化 | o-postgres-test 族 5434-5438 五端口+字母族租约（testdb_lease.sh），schema 隔离不互染 |
| GOCACHE | 假互斥 | T-0466 已按 checkout 分家 /tmp/gocache-<TOPKEY> |
| 戳域 | 真互斥（按 SHA） | fd7 同 SHA 戳域锁——同码并发互抹戳根修在案 |
| 树锁 | 真互斥（按树） | fd9 TOPKEY——同 checkout 串行，异树并行合法 |
| 槽位锁 | 车道级互斥 | /tmp/o-checktest-slot-<i>.lock OFD flock，i∈1..N |

结论：全局串行是历史保守——真实互斥面（test 谱资源）已被
槽+租约+戳域三层隔离，锁粒度最小化=车道级非消灭。

## 件① 车道数三级解析（checktest_slot.sh）

`O_CHECKTEST_SLOTS` env（应急/桩测）> `app_config verify.test_slots`
（dmwrite 可调 SSOT，fin_0343 种子=2）> 缺省 2。钳 [1,5]=testdb
池宽。config 读径=env FIN_PG_DSN→psql（deploy_watch cfg_get 同式），
桩测缝 O_CHECKTEST_SLOTS_PSQL/ENVF。读败/键缺/非数→缺省 2——
车道数属吞吐面非正确性面，不 fail-closed。
N=3+ 须 IO 余量实证（env-contention .mode 标判=超载实证闸在案）。

## 件② 验证必要性裁剪（check_all_scope.sh 五档）

原 scripts-sh 档推广为 **script-light**：变更面全中 Go 测试面零耦合
中性件（`*.sh`/`*.py` 全域、`scripts/**` 非码件）→免 go test 段，测面=变更脚本
件逐件语法检（bash -n / ast.parse——py_compile 写 __pycache__ 毒化
工作树拒盖戳同坑防）+同名 `*_test.{sh,py}` 桩谱。

**判据错配防线（spec②「判据表入仓可审计」）**：
- go test 实读面 carve-out 先于 `*.md` docs 桶判：`scripts/cognition/
  runbook.md`+`runbook.d/*`（cmd/core esc_runbook_align/audit_1110_probe
  os.ReadFile 实读）、`scripts/meta/*`（diagnosis_test 读径虽在 skip
  后成死码，复活即激活——fail-safe 归 full 不赌死码恒死）→full。
- 未知型（go.mod/go.sum/go.work/testdata/**/Dockerfile/yaml/json 等）
  →full fail-safe——testdata 系 go test 实读面不可豁。
- 各面 bash 闸步（env-reads/resident-units/config-write-domain/
  check-lines 等）在分档判定前恒跑不豁——豁免的只是 go test 段。

## 件③ 验证瘦身（画像机制）

`step()` 改计时版：步名+起刻，下一 step 落上步耗时入 STEP_TSV；
各分档支补 step 名（docs-only/script-light/scoped/merge-scoped/
full 皆有名——原 scoped/merge-scoped 无步名会把 go test 时长误记
到 funnel-census 头上）。画像在案=每跑 EXIT 陷阱收口 top3 步耗时
随车间量表行落 ops_event（ticket='check_all_run'）。
本票自身 check_all（FORCE_FULL 全谱）产出首份真谱——top3 见
ops_event check_all_run 行 top= 字段。

## 件④ 列车协同核查（land_queue.sh）

批量验证已闭合不破：合并点 check_all 一次（列车全列共享一次验，
spec①省 N-1 次串行验在案）；快径（合并树≡末支尖树+鲜戳≤6h）跳验
戳随树迁；急诊破门豁免合并验。车道并行化与批量正交——合并点验
=单进程占一槽，车道内串行批量语义不变。docs_only_diff 复审豁免
面不动（script-light 支仍走复审要件——保守向不松）。

## 件⑤ 车间量表（check_all_run → self_state 账页）

check_all EXIT 陷阱（GAUGE_ARM 后武装——戳复用/等锁超时/闸前亡
不产行；fail 败跑 rc=1 行照发）落 ops_event `量表/check_all_run`：
`mode rc wall slotwait hold test top3`。
selfstate_beat.go 新增段⑪验证车间：利用率=Σhold/(N槽×86400)
（hold=槽持窗真值）、排队龄=slotwait 峰/末、吞吐=24h 跑数。
利用率粗桶 u0..u3+排队旗 W 入指纹——逼近满槽桶变即重报，
「下次再逼近100%屏面先红」钉。

## 验收对照

- 两票并行验证墙钟<串行和：车道隔离实证——部署后 ops_event
  check_all_run 行 hold 窗口重叠可查；桩测② N=2 并行各得在案；
  本票 check_all 与在途 70090/70100 双跑并行实证（施工期三进程
  同刻持 slot-1/slot-2）。
- docs-only÷2 以上：script-light 档新增——*.sh/*.py/scripts 非码
  变更免 go test 段+不占槽不占 testdb（桩测+scope 锚在案）；
  deploy/web/.github 未钦定入快道，仍 full fail-safe。
- 钱径票全谱一秒不少：cmd/core 本票件走 CHECK_ALL_FORCE_FULL=1
  全谱（铁律）；未知型/testdata 仍 full fail-safe。
- top3 画像在案：check_all_run.top= 字段每跑留痕。
- 利用率/排队龄进 self_state：段⑪验证车间=在案（桩测四案绿）。
