package perfnav

import (
	"fmt"
	"math/big"
	"strings"
)

// decimal.go —— numeric/decimal 权威径工具（验收⑦：float 禁入）。
// big.Rat 精确有理数贯穿计算；入库 NUMERIC(38,18) 经 RatDecimal 定点
// 格式化（18 位小数截断面=分子分母整除不尽时 round-half-up）。

// ParseRat 十进制串→*big.Rat（"12354.2889"/"-0.0687154467" 精确；
// 空串/非法=err——权威径禁静默归零）。
func ParseRat(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("perfnav: 空数值串")
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("perfnav: 数值串非法 %q", s)
	}
	return r, nil
}

// RatMust ParseRat fixture 径——测试/种子用，非法即 panic。
func RatMust(s string) *big.Rat {
	r, err := ParseRat(s)
	if err != nil {
		panic(err)
	}
	return r
}

// RatOrNil nil 安全——*big.Rat 可空列（price/metric 显式缺）读面。
func RatOrNil(r *big.Rat) *big.Rat {
	if r == nil {
		return new(big.Rat)
	}
	return new(big.Rat).Set(r)
}

// RatDecimal *big.Rat→定点十进制串（scale 位小数，round-half-up，
// 负数对称）。NUMERIC(38,18) 入库格式——无科学计数法、无 float 往返。
func RatDecimal(r *big.Rat, scale uint) string {
	if r == nil {
		return ""
	}
	if r.Sign() == 0 {
		return "0." + strings.Repeat("0", int(scale))
	}
	neg := r.Sign() < 0
	a := new(big.Rat).Abs(r)
	// scaled = a.num * 10^scale / a.den，余数半进
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	num := new(big.Int).Mul(a.Num(), p)
	den := a.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// 2*rem >= den → 进位（half-up）
	twice := new(big.Int).Lsh(new(big.Int).Abs(rem), 1)
	if twice.Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	digits := q.String()
	if scale == 0 {
		if neg {
			return "-" + digits
		}
		return digits
	}
	for len(digits) <= int(scale) {
		digits = "0" + digits
	}
	intPart := digits[:len(digits)-int(scale)]
	fracPart := digits[len(digits)-int(scale):]
	if neg {
		return "-" + intPart + "." + fracPart
	}
	return intPart + "." + fracPart
}

// RatCmp 三量比较 nil 安全（nil=0 视同——显式缺与真零在计算面等价，
// 区分留 state/列 NULL 承载）。
func RatCmp(a, b *big.Rat) int {
	return RatOrNil(a).Cmp(RatOrNil(b))
}

// RatAdd/RatSub nil 安全加减。
func RatAdd(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(RatOrNil(a), RatOrNil(b)) }
func RatSub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(RatOrNil(a), RatOrNil(b)) }
func RatMul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(RatOrNil(a), RatOrNil(b)) }
func RatQuo(a, b *big.Rat) (*big.Rat, error) {
	if RatOrNil(b).Sign() == 0 {
		return nil, fmt.Errorf("perfnav: 除零")
	}
	return new(big.Rat).Quo(RatOrNil(a), RatOrNil(b)), nil
}
