---
id: display-string-as-machine-gate
title: 展示串不得当机器判据——note 前缀匹配闸+库级生命周期件无入口绕状态机
kind: pit
date: 2026-12-10
source: 工单O-100001（O-99980 落地后 COS 条件终审两缺口——navBy 缺腿闸/excluded 信息行、capscope.Retire 无生产径且裸 UPDATE fin_account）
---

# 展示串当机器判据 + 生命周期件无入口（O-100001）

O-99980 落地后终审揪出两处同族病灶：**把给人看的字符串当给机器
的判据**，以及**生命周期函数写了库没接生产径、内部还绕既有
状态机**。

## 病灶一：navBy 缺腿闸吃 note 前缀

`cmd/core/nav_gate.go` 原实现把 `MoneyRow.Note` 非空一律当「腿读败
缺腿」→ miss→err→本拍 NAV 不写，唯一豁免=`strings.Contains(note,
venueDeadMark)` 子串。O-99980 新增的 excluded/retired 信息行
（`Note="excluded·<lifecycle> scope裁定不计NAV"`）一旦 Binance/
Exness 活腿返回非零行即永久照挡 authoritative NAV 写径——当下休眠
纯属那些腿恰好返回零/缺席的运气。

**判据**：proto/DTO 上的展示字段（note=给人看的旁注）永远不做机器
语义判据。机器判据走 typed 字段（本案=`MoneyRow.note_kind` 枚举
串），展示文案随便改不伤闸。字符串前缀/子串匹配当 gate=脆弱耦合，
文案一演进闸语义即漂移。

**修法**：proto 加 `note_kind`（""=默认读败语义/excluded_scope=
scope 裁定信息行/dead_venue=结构死 venue 信息行）；全部产出点
双写（`markExcludedLeg` 单源 helper）；navBy 先认 typed kind，
`venueDeadMark` 子串留旧形兼容兜底。excluded-only=零可计腿→空
map 照出（诚实缺席，navSnapshot 零行写非假零 NAV 行）。

## 病灶二：Retire 库级件无入口+绕 fin_account 状态机

`capscope.Retire` 落地时只有测试引用——无 RPC/CLI/操作员径，生产
不可达；且函数内 `UPDATE fin_account SET state='closed'` 裸写绕过
`SetAccountState` 状态机（disabled 前置+fin_cashflow/fin_known_
residual 零引用核销+物理 DELETE/墓碑），还以 scope_id 充 account_id
撞键歧义。

**判据**：①生命周期函数落地即须配窄生产入口（RPC/CLI/操作员件
之一）——「库里有、没人调得着」=死代码假完成；②跨册联动副作用
必须复用既有状态机或显式裁定解耦，裸 UPDATE 他表状态列=绕闸。
资本退役≠operational 账户关闭（O-99980 rework 已定两册分工）——
Retire 删除 fin_account UPDATE，closure 归 SetAccountState 显式径；
venue roster 关闭保留（「本 venue 资本授权已绝」的执行闸后果，
由 scope 真值驱动非账户关闭）。

**入口**：`tools/capscope` CLI（dmconfig 先例）——retire 五参强制
（scope/actor/evidence/ticket/note=等效授权闸）+snapshot 只读；
审计行同事务落 ops_event（ticket/evidence/note 全字段）。

**测试锚**：`TestNavByNoteKindGate`（混合腿/excluded-only/真读败/
旧形兼容四案）+`TestRetireWorkflow` 改判（fin_account 保持 active
解耦断言+审计行字段）+`TestRetireRosterLastGate`（末活口 roster
关闭闸）+`TestBinanceMoneyRowsExcludedScope` 更新（excluded-only
空 map 新语义）。
