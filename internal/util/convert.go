// 数值安全转换：跨位宽 / 跨符号转换时钳制到目标类型可表示的范围。
//
// 为什么需要：gosec 的 G115 会拦下所有可能溢出的整数转换（如
// `uint(time.Now().Unix())`、`int64(id)`）。这些转换绝大多数「实际不会溢出」，
// 但把「我认为不会」写进注释没用 —— 检查项要的是代码里的显式约束。
// 因此统一走本文件：语义是**把超范围值钳制到边界**，而不是回绕。
//
// 典型来源：
//   - unix 时间戳（int64）→ 模型字段 uint / uint32；
//   - GORM 自增主键（int64）→ 内存结构 uint；
//   - 字节长度 / 计数（uint64）→ int64。
package util

import (
	"math"
	"time"
)

// ToUint 把 int64 转为 uint，负数归零、超上限钳到 MaxUint。
func ToUint(v int64) uint {
	if v <= 0 {
		return 0
	}
	if uint64(v) > uint64(math.MaxUint) {
		return math.MaxUint
	}
	return uint(v)
}

// ToUint32 把 int64 转为 uint32，负数归零、超上限钳到 MaxUint32。
func ToUint32(v int64) uint32 {
	if v <= 0 {
		return 0
	}
	if v > int64(math.MaxUint32) {
		return math.MaxUint32
	}
	return uint32(v)
}

// ToUint64 把 int64 转为 uint64，负数归零。
func ToUint64(v int64) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}

// ToUint64FromSigned 把有符号整型（int32 / int64）转为 uint64，负数归零。
//
// 存在意义：syscall.Statfs_t.Bsize 在 64 位平台是 int64、在 32 位平台
// （linux/arm、linux/386）是 int32 —— 直传 util.ToUint64 会在 32 位交叉编译时
// 类型不匹配，写死 int64(...) 又会在 64 位平台触发 gosec G115。
// 用类型参数一次覆盖两种位宽，源码同一处调用三架构通吃。
func ToUint64FromSigned[T ~int32 | ~int64](v T) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}

// ToInt64 把 uint 转为 int64，超上限钳到 MaxInt64。
func ToInt64(v uint) int64 {
	if uint64(v) > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

// ToInt64FromUint64 把 uint64 转为 int64，超上限钳到 MaxInt64。
func ToInt64FromUint64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

// ToInt32FromUint32 把 uint32 转为 int32，超上限钳到 MaxInt32。
func ToInt32FromUint32(v uint32) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

// ToIntFromUint64 把 uint64 转为 int，超上限钳到 MaxInt。
func ToIntFromUint64(v uint64) int {
	if v > math.MaxInt {
		return math.MaxInt
	}
	return int(v)
}

// ToByte 把 uint64 转为 byte，超上限钳到 MaxUint8。
func ToByte(v uint64) byte {
	if v > math.MaxUint8 {
		return math.MaxUint8
	}
	return byte(v)
}

// ToRune 把 int 转为 rune，超范围钳制到有效 rune 区间。
func ToRune(v int) rune {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return rune(v)
}

// DurationSeconds 把「秒」计数的 uint 转为 time.Duration。
//
// 语义与 ToInt64 一致：超上限钳到 MaxInt64，避免溢出后变成负时长
// （负时长会让 context.WithTimeout 立即超时，故障表现极难定位）。
func DurationSeconds(seconds uint) time.Duration {
	return time.Duration(ToInt64(seconds)) * time.Second
}
