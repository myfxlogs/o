// relay_write.go —— 写面挂点+活性闸③判件（O-54612 拆件——行棘轮同业归位）。
// /write/* 精确路径白名单端点挂载;healthy()=写径零容忍判集（upstream 死
// 即 sick——healthz boot 宽限/死窗自愈语义无涉写闸）。
package cmcweb

import (
	"fmt"
	"net/http"
	"time"
)

// serveWrite /write/* 路由——桌未挂 fail-closed 404（写径默认不存在）。
func (r *Relay) serveWrite(w http.ResponseWriter, req *http.Request) {
	if r.writeDesk == nil {
		http.Error(w, "写面桌未挂", http.StatusNotFound)
		return
	}
	r.writeDesk.ServeHTTP(w, req)
}

// healthy 写面活性闸③判件——与 healthz 同判集但 upstream 死即 sick
// （写径零容忍:healthz boot 宽限/死窗自愈语义无涉写闸）。
func (r *Relay) healthy() (bool, string) {
	r.mu.Lock()
	up := r.upAlive
	deadAt, beat, boot := r.upDeadAt, r.watchBeat, r.bootAt
	r.mu.Unlock()
	if age := time.Since(boot); age > 2*time.Minute && (beat.IsZero() || time.Since(beat) > 90*time.Second) {
		return false, fmt.Sprintf("watchdog 拍龄 %.0fs 超阈", time.Since(beat).Seconds())
	}
	if !up {
		win := time.Duration(0)
		if !deadAt.IsZero() {
			win = time.Since(deadAt)
		}
		return false, fmt.Sprintf("upstream 死（死窗 %.0fs）", win.Seconds())
	}
	return true, ""
}

// BindWriteDesk 写面桌挂点——/write/* 端点挂载（O-54612;mux 精确路径白名单,
// 与 /api/ GET-only 代理分径——proxy「写径永不放行」闸不破,写径=本端点显式开）。
func (r *Relay) BindWriteDesk(d *WriteDesk) { r.writeDesk = d }
