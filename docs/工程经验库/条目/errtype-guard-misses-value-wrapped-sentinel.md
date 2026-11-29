---
id: errtype-guard-misses-value-wrapped-sentinel
title: 分型闸只认 errors.As 类型包——值语义哨兵经 %w 链绕过归错账
kind: pit
date: 2026-11-29
source: 工单 O-46283（升件#46278 实证——DCD 内层 http 死线先爆走 dcd_feed_failed→failStreak→4连自停；#45761 外层分型只盖半张面）
---

# errors.As 分型闸的盲区：stdlib 值哨兵（context.DeadlineExceeded）不载自定义类型（O-46283）

**坑形**：`gate.go` scanTracked 用 `errors.As(err, &scanTimeoutError)`
分「期界超时 vs 真败」——只认**调用方显式包的类型**。但 feed/http
内层死线爆时 err 链是 `fmt.Errorf("...: %w", context.DeadlineExceeded)`
——stdlib **值哨兵**不产生自定义类型，errors.As 全落空→跌进
failStreak 连败账→>N 自停。外层 `ctx.Err()==DeadlineExceeded` 判
也只在包络真触时成立——内层先爆时外层 ctx 未死。两级判词各盖一半，
同一病灶从另一个口进来。

**判别式**（「按错误分型/分账」的判据点必查两层）：

1. **类型包≠值包**：errors.As 只穿自定义 error 类型；stdlib 哨兵
   （context.DeadlineExceeded/Canceled、sql.ErrNoRows、io.EOF 等）
   一律走 `errors.Is(err, sentinel)` 值判——两判并列不冲突，
   As 快径在前 Is 兜底在后。
2. **分型面枚举全错路**：上游每个 return err 的包裹点（%w 链）
   都可能是哨兵载体——改判据时先列「哪些 return 径可能携
   DeadlineExceeded」，别只修已见的那一条。
3. **语义等价归并**：内层死线与外层包络超时同为「端点慢非臂死」
   ——分账口径按**病类**不按**触发层**，归并后 timeoutStreak
   指数退避自动接管减压。

**禁线**：`context.Canceled` 不归超时类（关机径另语义——Is 判
值时两哨兵天然分立，勿合并）。

**收口实证**：O-46283——gate.go errors.As 败后补
`errors.Is(err, context.DeadlineExceeded)`→timeoutStreak++；
锚测 feed 返回 `fmt.Errorf("wrap: %w", DeadlineExceeded)` 实证
failStreak=0∧timeoutStreak=1，非死线反例照增。
