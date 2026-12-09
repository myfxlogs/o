---
schema_version: 2
id: bash-brace-default-and-psql-errorstop
kind: pitfall
status: verified
keywords: [bash, 参数默认值, 大括号, psql, ON_ERROR_STOP, 静默成功, RAISE, 写径]
risk: medium
source: 工单O-99560——ctointake.sh triage 实证两连坑；服务端 RAISE 拒写被 CLI 报「落账 id=」假成功
---

# `${4:-{}}` 吃成尾缀 `}` + psql 无 ON_ERROR_STOP = 写径假成功

## 判式①：bash 参数默认值含花括号必引
`${4:-{}}` 不是「默认 `{}`」——bash 把词边界解析成 `${4:-{}` + 字面 `}`，
参数已给时结果=`$4}`（尾巴多一个 `}`）。JSON payload 因此带尾缀尾巴，
首字符粗闸 `^\s*[{\[]` 照样放行，坏 JSON 直送服务端。
**写法**：`payload="${4:-}"; [ -n "$payload" ] || payload='{}'`，
或 `${4:-'{}'}`（词内引号参与去引号）。

## 判式②：psql 管道写径必须 ON_ERROR_STOP + stderr 不吞 + 返值验形
`psql -qAt` 无 `-v ON_ERROR_STOP=1` 时函数 `RAISE EXCEPTION` 只印 stderr、
rc 仍 0——外层 `||` 判不出败；再叠 `2>/dev/null` 连拒因一起吞，
CLI 打印「落账 id=<空>」=假成功（本票实测：evidence 必填被拒，
报成功，ops_event 零行——运气好 RAISE 在 INSERT 前回滚）。
三件套缺一不可：
- `psql -v ON_ERROR_STOP=1` → 异常 rc=3；
- 写径 stderr 合流（`2>&1` 进捕获）→ 拒因可读；
- 返值形验（`^[0-9]+$`）→ rc=0 返非 id 也 loud 拒。
读径同理受益：SQL 语法错不再静默吐半截空结果。

## 旁证
`ctointake_test.sh` 案7 尾段两桩（rc=3 拒因透传 / rc=0 非 id 拒）
即本判式回归锚。
