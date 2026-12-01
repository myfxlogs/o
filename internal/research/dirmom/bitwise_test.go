package dirmom

// bitwise_test.go —— O-52777 判词逐位等值锚（momZ/signalAge 新符号面——
// 旧码红证明时本件摘除）。
import (
	"math"
	"testing"
)

// (e) 判词逐位等值：扩取棒后 z/σ/mom 仍只按末 Lookback+1 根算——
// 与测试内同式手算全等（非近似）。
func TestOnsetVerdictBitwiseSame(t *testing.T) {
	rets := append([]float64{0.004, -0.003, 0.006, -0.002, 0.008, -0.004, 0.003, -0.006, 0.007, -0.001},
		rampRets(20, 0.002)...)
	cl := []float64{100}
	for _, r := range rets {
		cl = append(cl, cl[len(cl)-1]*math.Exp(r))
	}
	z, sigma, mom, ok := momZ(cl[len(cl)-21:], 20)
	if !ok {
		t.Fatal("momZ ok=false")
	}
	// 旧码等值式：同一输入全量逐位复算（n=21 时窗=全集——两式同源）。
	w := cl[len(cl)-21:]
	retsW := make([]float64, 0, 20)
	for i := 1; i < len(w); i++ {
		retsW = append(retsW, math.Log(w[i]/w[i-1]))
	}
	var mean float64
	for _, x := range retsW {
		mean += x
	}
	mean /= float64(len(retsW))
	var sd float64
	for _, x := range retsW {
		sd += (x - mean) * (x - mean)
	}
	sig2 := math.Sqrt(sd / float64(len(retsW)-1))
	mom2 := math.Log(w[20] / w[0])
	z2 := mom2 / (sig2 * math.Sqrt(20))
	if z != z2 || sigma != sig2 || mom != mom2 {
		t.Fatalf("判词非逐位等值: z=%v/%v sigma=%v/%v mom=%v/%v", z, z2, sigma, sig2, mom, mom2)
	}
	// 龄 helper 锚：信号不成立=age0 known；信号成立但向前棒算不了=known false。
	if a, k := signalAge([]float64{1, 1.001, 1.002}, 20, 0.5, 1.5); a != 0 || !k {
		t.Fatalf("弱信号龄应(0,true): %d %v", a, k)
	}
	if a, k := signalAge([]float64{1, 1.001, 1.002}, 20, 1.6, 1.5); a != 0 || k {
		t.Fatalf("信号成立棒不足应(0,false): %d %v", a, k)
	}
}
