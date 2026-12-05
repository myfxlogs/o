package okxws

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
)

// subscriptionFingerprint 订阅面指纹（okx.symbols 展开集+depth5 集）。
// 工单#55772：config.Generation 是全表代次——session_token/预算/摩擦参数
// 等无关键每写即触发全宇宙 WS 重连（okx.symbols 未变而 lifecycle.friction_at.okx
// 30-60min 回灌必写——ops_event#52297-52300/#54749-54752 与 flap 窗同拍实证）；
// 指纹只盖订阅输入，排序归一防
// 顺序噪音，目录 TTL 内新挂/下架经 Symbols 展开结果同样入纹。
func subscriptionFingerprint(syms, depth5 []string) string {
	a := append([]string(nil), syms...)
	b := append([]string(nil), depth5...)
	sort.Strings(a)
	sort.Strings(b)
	h := sha256.New()
	for _, s := range a {
		h.Write([]byte("s\x00" + s + "\x00"))
	}
	for _, s := range b {
		h.Write([]byte("d\x00" + s + "\x00"))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// subscriptionFingerprintNow 现读订阅面指纹。读败=err 上抛，看门狗径保
// 旧连接（无证据不杀活流）；重启径 symbols 自身仍 fail-closed。
func (c *Collector) subscriptionFingerprintNow(ctx context.Context) (string, error) {
	syms, err := c.symbols(ctx)
	if err != nil {
		return "", err
	}
	return subscriptionFingerprint(syms, c.depth5Symbols(ctx)), nil
}

// symbols 从 config 快照读标的集（JSON 数组；逐键 fail-closed——非 USDT 键域拒入计数）。
func (c *Collector) symbols(ctx context.Context) ([]string, error) {
	raw, err := c.cfg.Get(symbolsKey)
	if err != nil {
		return nil, err
	}
	var all []string
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("%s JSON 解析: %w", symbolsKey, err)
	}
	var out []string
	for _, s := range all {
		if s == "*" { // 宇宙放开：装配层实读面（SWAP 全谱+季度期货 tick）
			if c.ExpandSymbols == nil {
				return nil, errors.New("okx.symbols=* 但 ExpandSymbols 未挂——fail-closed")
			}
			exp, err := c.ExpandSymbols(ctx)
			if err != nil {
				return nil, fmt.Errorf("宇宙扩读败（fail-closed 不虚构标的集）: %w", err)
			}
			out = append(out, exp...)
			continue
		}
		if !isUSDTInst(s) {
			c.rej.Inc("non_usdt_instid")
			log.Printf("[okxws] 非 USDT 计价标的拒订: %s（业主令杂币不采）", s)
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, errors.New("标的集过滤后为空")
	}
	return out, nil
}
