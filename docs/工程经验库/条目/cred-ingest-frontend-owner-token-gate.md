---
id: cred-ingest-frontend-owner-token-gate
title: 凭据入仓前端化契形——POST /cred/ingest owner token 鉴权+credput 共享核+inbox 凭据名禁走（O-60950）
kind: contract
date: 2026-12-07
source: 工单O-60950 业主令2026-12-04④「前端去填写才是对的」——binance激活实战暴露文件管道=鲁贝戈德堡机（inbox传文件→scp→docker exec stdin→shred每跳明文窗口+容器可写层建筑陷阱）
---

# 凭据入仓唯一前端径——内存直进+owner 鉴权+共享核单源，文件道对凭据名机械关闭

**契形（现行法）**：

- **写径唯一**：`POST /cred/ingest`（cmd/core/cred_ingest.go，50051
  HTTP 面）——venue+fields JSON 直进内存→`internal/platform/
  credput.Ingest`（Seal→app_secrets upsert→回读 Open==原文回环
  自验→ops_event「凭据入仓」审计行）→响应只回键名+fp8。**值永不
  落盘/日志/响应/审计 note**——fp8=sha256(plain)[:8] 对拍用非鉴别用。
- **共享核单源**：`internal/platform/credput`——secput CLI 与前端
  端点同库逻辑（抽包禁复制粘贴）；secput 保留=运维兜底备胎
  （stdin/-file+shred 源文件径不动）。
- **鉴权硬闸**：`Authorization: Bearer <token>` 必携——验
  sha256(token) vs app_config `owner.ui_token_sha256` 常数比对
  （库存哈希非 token 本体，库面泄不泄可用凭据）；键缺/形坏=503
  fail-closed，缺/错 token=401 统一面不区分枚举。per-IP 12/h
  滑动窗率限；族写单事务原子（半族=形坏凭据病灶防）。
- **键名推导**：`<cred_ns>.<field>`——cred_ns=brokerCredNS 同源
  （roster cred_ns 真源→裸键族首户兼容→venue+'.'+seg 新户；
  cfd→mt5 段/cex→cex 段）。broker 向导 SubmitBrokerCred
  verify-then-write=并存专用径（先验后写拒无效凭据）；通用件径
  不验连——验连是向导的职责非存储的职责。
- **inbox 收窄**：凭据类文件名（cred/secret/api_key/apikey/passw/
  .env/private_key 词根）POST /inbox 机械 400——防呆非防奸
  （改名绕行=人败面，机防面在 owner token）。

**owner token  provisioning 径**：`openssl rand -hex 32` 生成→
`echo -n <token> | sha256sum` 取 hex→`INSERT INTO app_config
(key,value) VALUES('owner.ui_token_sha256','"<hex>"')`（credentialRE
凭证形自动归 owner 写域免册——DM 写径物理不可达）。前端 token
框=sessionStorage 会话级暂存（关页即焚，禁 localStorage）。

**推广判据**：

- 一切「高价值写面」（凭据/密钥/授权件）匿名可达=闸红——同源
  Origin 闸只挡浏览器 CSRF 不挡非浏览器客户端，owner token 是
  真鉴权。verify-then-write 端点（SubmitBrokerCred）残留匿名
  写面=可接受边界（无效凭据验连必拒写不进；泛型无验连径必须
  鉴权）。
- 凭据类文件名词表是收窄闸不是完备分类器——它拦「形显然的
  凭据件」，语义级凭据（改名后的 dump）归人防+审计面。
- Go string 不可清零——「零明文」可达形=不落盘+不进日志/
  响应/审计+读缓冲即清（secput 同律），GC 托管面如实声明。

**反证条件**：若日后 dashboard 整面上 owner 会话鉴权（非单端点
Bearer），本闸应并入会话面而非双轨并存——届时本条目升版。
