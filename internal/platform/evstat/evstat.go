// Package evstat —— 证据账纯函数件（工单O-52776）：日聚类统计/二项
// 下界/样本数反解/相关置信——零 DB 零 IO，全表驱动单测。
// 判据锚=skills/策略评估与仓位（B.12/1.01/C.04–C.06）+tQ975 表与
// internal/portfolio/lifecycle/gradgate.go 同值同界（lifecycle 同名件
// 去重另票，本包独立成件防并行票文件域冲突）。
package evstat

import "math"

// tQ975 Student-t 0.975 分位表（index=df 1..30；df>30→1.96 正态近似；
// index 0 占位不用——df<1 收敛 df=1）。
var tQ975 = [...]float64{
	0, 12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228,
	2.201, 2.179, 2.160, 2.145, 2.131, 2.120, 2.110, 2.101, 2.093, 2.086,
	2.080, 2.074, 2.069, 2.064, 2.060, 2.056, 2.052, 2.048, 2.045, 2.042,
}

// TQ975 Student-t 0.975 分位（df=自由度；df>30 收敛正态 1.96，df<1 按 1）。
func TQ975(df int) float64 {
	if df > len(tQ975)-1 {
		return 1.96
	}
	if df < 1 {
		df = 1
	}
	return tQ975[df]
}

// MeanSD 样本均值/样本标准差（ddof=1；N=0 返 0/0，N=1 sd=0）。
func MeanSD(xs []float64) (mean, sd float64) {
	n := float64(len(xs))
	if n == 0 {
		return 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= n
	if n < 2 {
		return mean, 0
	}
	var v float64
	for _, x := range xs {
		d := x - mean
		v += d * d
	}
	return mean, math.Sqrt(v / (n - 1))
}

// ClusterStat 日聚类统计：xs=每簇一个数（簇内已先聚合——有效样本
// =簇数非原始笔数）。t=mean/(sd/√n)；lb/ub=mean∓TQ975(n−1)·sd/√n
// 双侧 95% 界；n<2 时 t/lb/ub=NaN（证据不足显式不判）。
func ClusterStat(xs []float64) (n int, mean, sd, t, lb, ub float64) {
	n = len(xs)
	mean, sd = MeanSD(xs)
	if n < 2 {
		return n, mean, sd, math.NaN(), math.NaN(), math.NaN()
	}
	se := sd / math.Sqrt(float64(n))
	t = mean / se
	h := TQ975(n-1) * se
	return n, mean, sd, t, mean - h, mean + h
}

// BinomLB B.12 胜率置信下界：L=P−z·√(P(1−P)/(N−1))；n<2→NaN；
// 下限截 0（小样本下界宽到无信息如实显）。
func BinomLB(wins, n int, z float64) float64 {
	if n < 2 {
		return math.NaN()
	}
	p := float64(wins) / float64(n)
	l := p - z*math.Sqrt(p*(1-p)/float64(n-1))
	if l < 0 {
		return 0
	}
	return l
}

// NeedN 反解所需样本数：ceil((z·sd/mean)²)——单侧 z 下让均值
// 置信界过零的最小 N；mean≤0→-1（非正均值加同分布样本证不出 >0，
// 读面显 ∞ 语义）。
func NeedN(mean, sd, z float64) int {
	if mean <= 0 {
		return -1
	}
	v := z * sd / mean
	return int(math.Ceil(v * v))
}

// Pearson 积差相关系数；长度不齐/n<2/零方差→NaN。零方差判含
// FP 噪声地板——同值 float64 列经均值累加后 sd≈1e-18 非精确 0，
// 不设下限会产出 r=±1 伪相关（读面说谎）；sd<1e-12 对收益/R
// 尺度=数值常数如实判 NaN。
func Pearson(xs, ys []float64) float64 {
	if len(xs) != len(ys) || len(xs) < 2 {
		return math.NaN()
	}
	mx, sx := MeanSD(xs)
	my, sy := MeanSD(ys)
	if sx < 1e-12 || sy < 1e-12 {
		return math.NaN()
	}
	var cov float64
	for i := range xs {
		cov += (xs[i] - mx) * (ys[i] - my)
	}
	return cov / (sx * sy * float64(len(xs)-1))
}

// FisherZ C.04–C.06：F=.5·ln((1+r)/(1−r))，Z=F·√(n−3)——样本相关
// 系数转 Z 分判「此相关异于零」（n≤3→NaN，|r|=1→±Inf 如实）。
func FisherZ(r float64, n int) float64 {
	f := 0.5 * math.Log((1+r)/(1-r))
	return f * math.Sqrt(float64(n-3))
}
