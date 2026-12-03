---
schema_version: 2
id: scan-null-kills-source-reader
kind: pitfall
risk: high
status: verified
keywords: [rows.Scan, NULL, jsonb ->>, COALESCE, 整源读败, 可空列, fail-closed]
scope: [cmd/core/riskaudit_book.go, Go rows.Scan 读面全谱, 可空列/JSON 取值扫描面]
summary: 可空列（jsonb->>'key' 键缺、可空 text/timestamptz）直扫 string/time.Time=scan error——单源装配行若整段 return err 则该数据源整体读败（风险审计五源失一源全无该源原子）；收编径=SQL 侧 COALESCE 或 Go 侧 *T/指针扫描，不可测语义由质量标显形非读败。
first_seen: 2026-12-03
last_verified: 2026-12-03
skills: []
evidence_refs:
  - type: doc
    ref: cmd/core/riskaudit_book.go（raBotAtoms/raCMCAtoms COALESCE 收编注释）
  - type: doc
    ref: migrations/fin_0219_okxgrid.sql（last_details jsonb 可空）/migrations/fin_0046_trx_cmc_tables.sql（instrument_id/direction/fetched_at 全可空）
  - type: ops_event
    ref: "复审#60133 O-54618 返修指令件⑤（bot singleAmt/gridNum NULL scan 潜在整源读败）"
repro_or_symptom: "fin_bot_order.last_details 为 NULL（fin_0219 schema 可空 jsonb）或 params 无 gridNum 键时，`b.last_details->>'singleAmt'`/`b.params->>'gridNum'` 返回 SQL NULL——`rows.Scan(&sa,&gn)` 扫 string 即 `converting NULL to string is unsupported` 整段 return err→raAtoms add('bot') 记 gap 跳过，全部网格 bot 原子缺席（同理 fin_cmc_positions 的 instrument_id/direction 可空、max(fetched_at) 可 NULL 扫 time.Time 同炸）。O-54618 复审实证病灶面：不是行级降级而是源级静默消失。"
fix_and_prevention: "①SQL 侧 COALESCE 收编：`COALESCE(b.last_details->>'singleAmt','')`/`COALESCE(p.direction,'')`——空串走解析兜底链；②Go 侧 *T 收编：`max(fetched_at)` 扫 *time.Time，NULL→零值 asof+stale 显形；③聚合源读面审计纪律：逐列核 schema is_nullable——多行源任一可空列直扫非指针型=源级读败非行级降级；④不可测行语义（direction='' → Net=NaN+direction_unmeasured）由质量标显形，不借读败遮丑。"
---
# scan NULL 整源读败——可空列直扫非指针型=源级静默消失

（见 front matter；本条由 O-54618 复审 #60133 件⑤返修触发——同族坑
close-path-gate-denial-unreachable 条目已有 Scan NULL 个例在案，本条
固化的是「多行源装配面任一可空列直扫=整源读败」的审计纪律。）
