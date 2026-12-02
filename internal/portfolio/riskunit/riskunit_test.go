package riskunit

import "testing"

func near(t *testing.T, got, want, tol float64, what string) {
	t.Helper()
	if d := got - want; d > tol || d < -tol {
		t.Fatalf("%s: got %.6f want %.6f (±%.3f)", what, got, want, tol)
	}
}

// 原书 §1 算例：2:1 币 40 赌（+2/−1 各 20 次，bl=−1）@f=.25 → TWR=10.55。
func TestCoinTossTWR(t *testing.T) {
	trades := make([]float64, 0, 40)
	for i := 0; i < 20; i++ {
		trades = append(trades, 2, -1)
	}
	near(t, HPR(2, -1, .25), 1.5, 1e-9, "HPR win")
	near(t, HPR(-1, -1, .25), .75, 1e-9, "HPR loss")
	twr := TWR(trades, -1, .25)
	near(t, twr, 10.55, .01, "TWR f=.25")
	if f, _ := OptimalF(trades, -1, 0); f < .245 || f > .255 {
		t.Fatalf("OptimalF=%.4f want≈.25", f)
	}
}

// (2.02) T=.50/.2428×(−1)/−.25=8.24；(2.03) EQ=400→404.24。
func TestThresholdGeometric(t *testing.T) {
	near(t, ThresholdGeometric(.50, .2428, -1, .25), 8.24, .005, "(2.02) T")
	near(t, ConvertedThreshold(400, 8.24, -1, .25), 404.24, .01, "(2.03) T_conv")
	near(t, GAT(1.0607, 4), .2428, .001, "GAT=(G−1)f$")
}

// 原书 §3 算例：bl=−4899.57,f=.744→f$=6585.44；EQ=25000→K=25000/6585.44≈3.80。
func TestFDollarAndUnits(t *testing.T) {
	near(t, FDollar(-4899.57, .744), 6585.44, .01, "f$=Q")
	near(t, Units(25000, .744, 4899.57), 3.7964, .001, "n=E/Q")
	near(t, FImplicit(3, 4899.57, 25000), .5880, .001, "隐含 f")
	if got := Units(0, .744, 4899.57); got != 0 {
		t.Fatalf("zero equity units=%v", got)
	}
	if got := Units(25000, .744, -1); got != 0 {
		t.Fatalf("negative rUnit units=%v", got)
	}
}

// 原书 §8.08 三系统算例：f$=[2500,2000,3000]，margin$=[2000×3] → U=.4167。
func TestMarginCapU(t *testing.T) {
	near(t, MarginCapU([]float64{2500, 2000, 3000}, []float64{2000, 2000, 2000}), .4167, .001, "8.08 U")
	if u := MarginCapU([]float64{1, 2}, []float64{1}); u != 0 {
		t.Fatalf("mismatched len U=%v", u)
	}
	if u := MarginCapU([]float64{10}, []float64{1}); u != 1 {
		t.Fatalf("U>1 must cap 1, got %v", u)
	}
	near(t, PortfolioCap([]float64{2500, 2000, 3000}, []float64{2000, 2000, 2000}, []float64{1.25, 1, 1}), .4167, .001, "w>1 U 不变")
	near(t, PortfolioCap([]float64{2500, 2000, 3000}, []float64{2000, 2000, 2000}, []float64{3, 1, 1}), .3333, .001, "w=3 摊薄 cap")
}

// 边界退化面——度量层对零/负输入一律 0（fail-closed 不虚造读数）。
func TestDegenerateInputs(t *testing.T) {
	if v := TWR(nil, -1, .5); v != 1 {
		t.Fatalf("empty trades TWR=%v want 1 (恒等积)", v)
	}
	for _, v := range []float64{
		HPR(1, 0, .5), HPR(1, -1, 0),
		GeometricMean(0, 3), GeometricMean(2, 0), FDollar(0, .5),
		GAT(0, 4), FImplicit(0, 1, 1), ThresholdGeometric(0, 1, -1, .5),
		ConvertedThreshold(0, 1, -1, .5), MarginCapU(nil, nil),
		PortfolioCap([]float64{0}, []float64{1}, nil),
	} {
		if v != 0 {
			t.Fatalf("degenerate input non-zero %v", v)
		}
	}
}
