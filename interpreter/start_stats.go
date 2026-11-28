package interpreter

import (
	"time"

	"chronospp/object"
)

// startStats 一次 start() 调用的计时统计
type startStats struct {
	PerTask []time.Duration // 每个任务各自的执行时间
	Total   time.Duration   // 整体耗时（并行情况下接近最慢的那个）
}

// lastStartStats 最近一次 start() 的统计，供 startTime() 读取。
// 本文件和平台无关，!js 与 js 两个实现共用。
var lastStartStats startStats

// cancelSignal 任务被 close() 取消时，循环返回的特殊值
type cancelSignal struct{}

func (c *cancelSignal) Type() object.ObjectType { return "CANCEL" }
func (c *cancelSignal) Inspect() string         { return "<canceled>" }

// CANCELED 取消标记，!js 和 js 两版共用
var CANCELED object.Object = &cancelSignal{}
