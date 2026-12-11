// perfnav_flowev.go —— O-100003② B2 流完备性证据行：ops_event
// 摘要（窗口/页数/条数/hash）——CTO④双层落点调用侧执，禁专表。
package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"o/internal/ledger/perfnav"
)

// ── B2 流完备性证据行（O-100003②——ops_event 摘要+forensics
// 明细双层，禁专表）：earn bill 扫描窗口/页数/条数/hash 落
// ops_event note，明细件落 share/forensics。earnReconGates
// 对 recon 腿的 FlowEvidenceRef 校验已在域层；本件=调用侧
// 证据留痕面。 ─────────────────────────────────────────

// perfnavFlowEvidenceB2 Earn 本金流扫描证据行——由 epoch recon
// 调用侧在 ReconstructEarnEpochPrincipal 前后各发一行
// （pre/post 双行夹逼扫描窗）。seat/event 钉死 'o-core'/'量表'
// 走量表面非升件（完备性证据非告警——CTO④双层落点：本行=ops_
// event 摘要，明细件=调用侧 share/forensics 文件）。
func perfnavFlowEvidenceB2(ctx context.Context, pool *pgxpool.Pool,
	navDate time.Time, asset, evidenceRef string,
	scan *perfnav.EarnBillScan) {
	if scan == nil || pool == nil {
		return
	}
	var sb strings.Builder
	for _, f := range scan.Flows {
		fmt.Fprintf(&sb, "%s|%s|%s\n", f.FlowKey, f.Direction, f.EvidenceRef)
	}
	sum := sha256.Sum256([]byte(sb.String()))
	note := fmt.Sprintf("perfnav earn flow 扫描证据 nav=%s asset=%s win=(%s] pages=%d rows=%d inwin=%d transfers=%d flows=%d anomalies=%d hash=%x ref=%s",
		navDate.Format("2006-01-02"), asset,
		navDate.UTC().Format(time.RFC3339), scan.Pages, scan.RowsScanned,
		scan.RowsInWindow, scan.TransferRows, len(scan.Flows),
		len(scan.Anomalies), sum[:8], evidenceRef)
	_, _ = pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('o-core','量表','O-100003',$1)`, note)
}
