package domain

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

const (
	// RatioScale scales a multiplier into integer micro-units (1.00x = 1_000_000) so no floats enter storage or comparisons
	// (微倍率缩放因子，1.00x = 1_000_000，确保落库与比对全链路不出现浮点数)
	RatioScale int64 = 1_000_000

	// MaxRatioMicros caps upstream ratios at 10_000x to reject absurd or corrupted upstream payloads
	// (微倍率安全上限 10_000x，拒绝异常或畸形的上游数值)
	MaxRatioMicros int64 = 10_000 * RatioScale

	// DeltaBpsScale converts a fractional ratio delta into basis points (+1.00% = +100)
	// (万分比缩放因子，+1.00% = +100)
	DeltaBpsScale int64 = 10_000

	// DeltaDirectionUp, DeltaDirectionDown and DeltaDirectionFlat describe ratio movement relative to baseline
	// (相对基线的涨跌方向常量)
	DeltaDirectionUp   = "up"
	DeltaDirectionDown = "down"
	DeltaDirectionFlat = "flat"
)

// FloatToRatioMicros converts an upstream JSON float into integer micro-units in a single boundary rounding step.
// NaN, Inf, negative values, and values above 10_000 are rejected
// (仅在解析上游 JSON 边界做单次四舍五入转换为整数微倍率；拒绝 NaN、Inf、负值及超过 10_000 的脏值)
func FloatToRatioMicros(v float64) (int64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > float64(MaxRatioMicros)/float64(RatioScale) {
		return 0, false
	}
	micros := int64(math.Round(v * float64(RatioScale)))
	if micros < 0 || micros > MaxRatioMicros {
		return 0, false
	}
	return micros, true
}

// CalcDeltaBps computes round((today - baseline) * 10000 / baseline) using arbitrary-precision integers
// (half away from zero) so large inputs cannot overflow int64. Returns 0 when baseline <= 0 or unchanged
// (用 math/big 执行先乘后除、半入远离零的单次四舍五入，彻底防止 int64 溢出；基线 <= 0 或持平时返回 0)
func CalcDeltaBps(baseline, today int64) int64 {
	if baseline <= 0 || today == baseline {
		return 0
	}
	diff := new(big.Int).Sub(big.NewInt(today), big.NewInt(baseline))
	neg := diff.Sign() < 0
	absDiff := new(big.Int).Abs(diff)

	num := new(big.Int).Mul(absDiff, big.NewInt(DeltaBpsScale))
	den := big.NewInt(baseline)
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))

	// Half away from zero: increment magnitude when 2*r >= den (半入远离零：2*r >= den 时进 1)
	twiceR := new(big.Int).Lsh(r, 1)
	if twiceR.Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}

	if neg {
		q.Neg(q)
	}
	if !q.IsInt64() {
		if neg {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	return q.Int64()
}

// DeltaDirection reports "up", "down", or "flat" by comparing today against baseline directly,
// so 0 -> non-zero still classifies as "up" even though CalcDeltaBps returns 0
// (直接比较今日与基线返回 up / down / flat，使基线为 0 涨到非 0 仍归类为上涨)
func DeltaDirection(baseline, today int64) string {
	switch {
	case today > baseline:
		return DeltaDirectionUp
	case today < baseline:
		return DeltaDirectionDown
	default:
		return DeltaDirectionFlat
	}
}

// FormatRatioMicros renders micro-units with at least 2 decimal places and trims redundant trailing zeros
// (将微倍率格式化为至少 2 位小数、去掉末尾多余 0 的字符串)
func FormatRatioMicros(micros int64) string {
	sign := ""
	var abs uint64
	if micros < 0 {
		sign = "-"
		abs = uint64(-(micros + 1)) + 1
	} else {
		abs = uint64(micros)
	}

	whole := abs / uint64(RatioScale)
	frac := abs % uint64(RatioScale)
	fracStr := fmt.Sprintf("%06d", frac)
	for len(fracStr) > 2 && fracStr[len(fracStr)-1] == '0' {
		fracStr = fracStr[:len(fracStr)-1]
	}
	return fmt.Sprintf("%s%d.%s", sign, whole, fracStr)
}

// FormatDeltaBps renders basis points as a signed percentage string (e.g. +17.6%, -25%, 0%)
// (将万分比格式化为带符号百分比字符串，如 +17.6%、-25%、0%)
func FormatDeltaBps(bps int64) string {
	if bps == 0 {
		return "0%"
	}
	sign := "+"
	var abs uint64
	if bps < 0 {
		sign = "-"
		abs = uint64(-(bps + 1)) + 1
	} else {
		abs = uint64(bps)
	}

	whole := abs / 100
	frac := abs % 100
	if frac == 0 {
		return fmt.Sprintf("%s%d%%", sign, whole)
	}
	fracStr := strings.TrimRight(fmt.Sprintf("%02d", frac), "0")
	return fmt.Sprintf("%s%d.%s%%", sign, whole, fracStr)
}
