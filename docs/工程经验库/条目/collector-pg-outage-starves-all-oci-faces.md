---
schema_version: 2
id: collector-pg-outage-starves-all-oci-faces
kind: pitfall
risk: high
status: verified
keywords: [o-collecto, 岗终, roster register, 断流簇, 面断流, PG 断供, systemd restart, feed_esc_faces, dsfresh, 数据集鲜度]
scope: [OCI 采集器, 面断流复核, 断流簇聚合升件, 采集写径]
summary: o-collecto 启动序列 roster register/hostmetrics 首拍写 PG 写败即岗终 exit（非降级续跑），写径 DSN 全指 127.0.0.1 隧道口至 SG 侧库——SG 侧断供窗内 systemd 每 ~10s 重启循环（12-09 06:52→07:28 实证 ~216 次），OKX 公共 WS/depth5/ticks、MT5 桥行情、蒸馏四面、ds_md_*/ds_fin_cmc_* 全体断流成簇爆。面断流簇复核先查宿主采集器 journal 存活与写径连通，不逐面查订阅——PG 断供时逐面根修全白做；PG 恢复后采集器自愈，全鲜=销账零码改。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: task
    ref: O-99780（断流簇复核 #98322/#98323/#98359-98367，末鲜 12-09 06:50Z；journalctl 实证 dev 写败+岗终循环 06:52→07:28；复核 12-10 01:33Z 全 13 面 probe 查询鲜度全过 dead 阈）
---

# 采集器注册段 fail-fast = 单点断供饿死全簇

**坑形**：OCI `o-collecto` 启动序列里 roster register/hostmetrics 首拍
写 PG——**写败即 岗终 exit**（非降级续跑）。其写径 DSN 全部指
`127.0.0.1` 隧道口（5435/15433→SG 侧库），SG 侧断供窗内 systemd
Restart 循环（实证 12-09 06:52→07:28 约 216 次重启、每 ~10s 一拍），
期间
OKX 公共 WS/depth5/ticks、MT5 桥行情、蒸馏四面、ds_md_* 数据集、
ds_fin_cmc_* 全部断流——表面是十几个独立故障，实为**一根因**：
下游 PG 不可达。

**面断流簇并件判式已对**：`feed_esc_faces.go` 同 root 簇键并件
（OKX公共WS簇=同 o-collecto 单连接），但 ds_* 数据集面与蒸馏面是
各自 TTL 独立升件——断供窗内必然「簇爆」。**复核断流簇先查宿主
采集器存活，不逐面查订阅**——PG 断供时逐面根修全是白做。

**判别**：`journalctl --user -u o-collecto` 见 `dev 写败: failed to
connect`+`岗终: ...register: roster` 连发=PG 断供型崩溃循环；面鲜度
全体同刻冻结（末鲜聚簇）=同根因实锤，非多故障并发。

**修法（复核径）**：不逐面施工——等 PG 恢复采集器自愈后，按各面
probe 查询复核鲜度 vs dead 阈，全鲜=销账。真断者才按簇定位订阅/
桥接/写径。本案 07:28 PG 恢复→采集器稳定→全簇自愈，零码改。

**推广**：凡「多数据面同时断流」先问公共依赖（PG/网关/凭据），再问
各面自身——fan-in 型故障的簇爆是症状不是病灶。采集器「注册即死」
设计在 PG 长断供下=重启风暴，是否改降级续跑属另案裁量。
