package evstat

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// 工单O-52776 evidence 向量：dir_perp_mom 纸面 kind='pnl' 按 UTC 日
// 合计 18 日（2026-11-14→12-01）——mean≈88.3 sd≈736.2 t≈0.51。
var dirMom18d = []float64{
	167.4, -180.1, 80.1, 27.2, -1.8, 1557.3, -45.8, 3.2, 59.8,
	-126.4, 2008.7, -913.9, -1146.0, -3.6, 687.3, -253.8, 13.0, -343.6,
}

func TestClusterStatDirMomVector(t *testing.T) {
	n, mean, sd, tt, lb, ub := ClusterStat(dirMom18d)
	if n != 18 {
		t.Fatalf("n=%d 期 18", n)
	}
	if !near(mean, 88.3, 0.05) || !near(sd, 736.2, 0.5) || !near(tt, 0.51, 0.01) {
		t.Fatalf("向量出界: mean=%.4f sd=%.4f t=%.4f", mean, sd, tt)
	}
	if math.IsNaN(lb) || math.IsNaN(ub) || lb >= mean || ub <= mean {
		t.Fatalf("界异常: lb=%.3f ub=%.3f mean=%.3f", lb, ub, mean)
	}
	// t 手算对拍：mean/(sd/√n)
	if !near(tt, mean/(sd/math.Sqrt(18)), 1e-9) {
		t.Fatalf("t 式不符: %.6f", tt)
	}
}

func TestMeanSD(t *testing.T) {
	cases := []struct {
		name     string
		xs       []float64
		mean, sd float64
		sdIsZero bool
	}{
		{"空", nil, 0, 0, true},
		{"单值", []float64{5}, 5, 0, true},
		{"全同", []float64{3, 3, 3, 3}, 3, 0, true},
		{"常规", []float64{1, 2, 3, 4, 5}, 3, math.Sqrt(2.5), false},
		{"负均", []float64{-2, -4}, -3, math.Sqrt2, false},
	}
	for _, c := range cases {
		m, s := MeanSD(c.xs)
		if !near(m, c.mean, 1e-9) {
			t.Fatalf("%s mean=%.6f 期 %.6f", c.name, m, c.mean)
		}
		if c.sdIsZero {
			if s != 0 {
				t.Fatalf("%s sd=%v 期 0", c.name, s)
			}
		} else if !near(s, c.sd, 1e-9) {
			t.Fatalf("%s sd=%.6f 期 %.6f", c.name, s, c.sd)
		}
	}
}

func TestTQ975(t *testing.T) {
	// 对拍 gradgate.tQ975At 同值表（df1..30 逐项钉死）
	want := []float64{0, 12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365,
		2.306, 2.262, 2.228, 2.201, 2.179, 2.160, 2.145, 2.131, 2.120,
		2.110, 2.101, 2.093, 2.086, 2.080, 2.074, 2.069, 2.064, 2.060,
		2.056, 2.052, 2.048, 2.045, 2.042}
	for df := 1; df <= 30; df++ {
		if got := TQ975(df); got != want[df] {
			t.Fatalf("df=%d TQ975=%.3f 期 %.3f", df, got, want[df])
		}
	}
	if TQ975(31) != 1.96 || TQ975(100) != 1.96 {
		t.Fatalf("df>30 应收敛 1.96: %v %v", TQ975(31), TQ975(100))
	}
	if TQ975(0) != 12.706 || TQ975(-3) != 12.706 {
		t.Fatalf("df<1 应收敛 df=1: %v %v", TQ975(0), TQ975(-3))
	}
}

func TestClusterStatEdges(t *testing.T) {
	n, mean, sd, tt, lb, ub := ClusterStat(nil)
	if n != 0 || mean != 0 || sd != 0 {
		t.Fatalf("空输入: n=%d mean=%v sd=%v", n, mean, sd)
	}
	for _, v := range []float64{tt, lb, ub} {
		if !math.IsNaN(v) {
			t.Fatalf("n<2 统计量应 NaN: %v", v)
		}
	}
	n, _, _, tt, lb, ub = ClusterStat([]float64{7})
	if n != 1 || !math.IsNaN(tt) || !math.IsNaN(lb) || !math.IsNaN(ub) {
		t.Fatalf("单元素应 n=1+NaN 界: n=%d t=%v lb=%v ub=%v", n, tt, lb, ub)
	}
	// 全同值 n≥2：sd=0→se=0→t=±Inf/NaN 如实不炸
	n, mean, sd, _, lb, ub = ClusterStat([]float64{2, 2, 2})
	if n != 3 || sd != 0 || lb != mean || ub != mean {
		t.Fatalf("全同值: n=%d sd=%v lb=%v ub=%v mean=%v", n, sd, lb, ub, mean)
	}
}

func TestBinomLB(t *testing.T) {
	// 手算：wins=6,n=10,z=1.645 → P=.6, L=.6-1.645*sqrt(.24/9)=.6-.26862=.33138
	if got := BinomLB(6, 10, 1.645); !near(got, 0.33138, 1e-4) {
		t.Fatalf("BinomLB=%.5f 期≈0.33138", got)
	}
	if !math.IsNaN(BinomLB(1, 1, 1.645)) || !math.IsNaN(BinomLB(0, 0, 1.645)) {
		t.Fatal("n<2 应 NaN")
	}
	// 截 0：wins=1,n=10 → L=.1-1.645*sqrt(.09/9)=.1-.1645<0→0
	if got := BinomLB(1, 10, 1.645); got != 0 {
		t.Fatalf("负下界应截 0: %v", got)
	}
}

func TestNeedN(t *testing.T) {
	// ceil((1.645*0.2/0.05)^2)=ceil(43.2964)=44
	if got := NeedN(0.05, 0.2, 1.645); got != 44 {
		t.Fatalf("NeedN=%d 期 44", got)
	}
	if NeedN(0, 0.2, 1.645) != -1 || NeedN(-0.01, 0.2, 1.645) != -1 {
		t.Fatal("mean≤0 应返 -1")
	}
	if NeedN(0.1, 0, 1.645) != 0 {
		t.Fatalf("sd=0 应返 0: %d", NeedN(0.1, 0, 1.645))
	}
}

func TestPearson(t *testing.T) {
	if got := Pearson([]float64{1, 2, 3}, []float64{2, 4, 6}); !near(got, 1, 1e-9) {
		t.Fatalf("共线 r 应=1: %v", got)
	}
	if got := Pearson([]float64{1, 2, 3}, []float64{6, 4, 2}); !near(got, -1, 1e-9) {
		t.Fatalf("反线 r 应=-1: %v", got)
	}
	if got := Pearson([]float64{1, 2, 3, 4}, []float64{1, 1, 1, 2}); got <= 0 || got >= 1 {
		t.Fatalf("非完美相关应在 (-1,1): %v", got)
	}
	for _, c := range []struct{ xs, ys []float64 }{
		{[]float64{1, 2}, []float64{1}},
		{[]float64{1}, []float64{1}},
		{[]float64{1, 1, 1}, []float64{1, 2, 3}},
		{nil, nil},
	} {
		if !math.IsNaN(Pearson(c.xs, c.ys)) {
			t.Fatalf("退化输入应 NaN: %v~%v", c.xs, c.ys)
		}
	}
}

func TestFisherZ(t *testing.T) {
	if got := FisherZ(0, 20); got != 0 {
		t.Fatalf("r=0 Z 应=0: %v", got)
	}
	// r=0.5,n=10：F=.5*ln3=0.54931，Z=F*sqrt(7)=1.4534
	if got := FisherZ(0.5, 10); !near(got, 1.4534, 1e-3) {
		t.Fatalf("FisherZ=%.4f 期≈1.4534", got)
	}
	if got := FisherZ(0.5, 3); got != 0 {
		t.Fatalf("n=3 应 Z=0（√0）: %v", got)
	}
	if !math.IsNaN(FisherZ(0.5, 2)) {
		t.Fatal("n<3 应 NaN")
	}
}
