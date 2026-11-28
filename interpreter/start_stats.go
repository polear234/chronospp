package interpreter

import "time"

// startStats 一次 start() 调用的计时统计
type startStats struct {
	PerTask []time.Duration // 每个任务各自的执行时间
	Total   time.Duration   // 整体耗时（并行情况下接近最慢的那个）
}

// lastStartStats 最近一次 start() 的统计，供 startTime() 读取。
// 本文件和平台无关，!js 与 js 两个实现共用。
var lastStartStats startStats
