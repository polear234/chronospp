package object

import (
	"sync"
	"sync/atomic"
)

// ── 全局解释器锁（GIL） ─────────────────────────────────────
//
// 设计目标：既要 start() 真正并行，又绝不允许数据竞争。
//
// 走过的弯路（记录下来避免重走）：
//   1. 语句级全局锁：能消除 "concurrent map writes"，但取 goroutine ID
//      要解析 runtime.Stack（~7µs/次），热路径上让单任务 0.29s → 169s。
//   2. 给 Hash/Array/Environment 各自加读写锁：线程安全了，但
//      `counter = counter + 1` 是「读-改-写」三步，每步单独加锁
//      挡不住丢失更新（实测 8 任务 × 200 次，counter 只涨到 191）。
//   3. 结论：细粒度锁无法表达「一个语句序列的原子性」。
//
// 最终方案 —— GIL（和 CPython 同思路）：
//   - 同一时刻只有**一个任务**在执行脚本代码 → 所有共享状态天然安全，
//     不需要给 Hash/Array/Environment 加任何锁
//   - 任务在**阻塞操作**（sleep / 网络 / 文件 / 子进程）时释放 GIL，
//     别的任务可以推进 → 这就是真实的并行来源（IO 并行）
//   - CPU 密集的脚本任务是串行的（和 Python 的 threading 一致，
//     这是解释器语言的固有特性；要真并行需要字节码 VM + 独立栈）
//
// 与 Python 的差异：没有 gil 切换的时间片（不需要，因为脚本执行不会
// 无限期霸占 —— 唯一的长任务就是 CPU 计算，那种情况本来也不该并行）。

// gil 是全局解释器锁。
//
// 为什么用普通 Mutex 而不需要可重入：
//   - Eval 里**不加锁**，只有「任务边界」和「阻塞点」加锁
//   - 一次脚本执行从入口持锁，中途只在阻塞时让出
//   - 因此不存在同一 goroutine 重复获取的情况，无需 goroutine ID
var gil sync.Mutex

// gilHeld 标记 GIL 是否被持有。
// ReleaseGIL 在 GIL 未持有时直接返回（安全释放），
// 防止「入口点没加锁但 runParallel 尝试释放」的 panic。
var gilHeld atomic.Bool

// parallelDepth 记录当前有多少个并行任务在跑（start() 派生的）。
//
// 用途：解读器在 GIL 下**本来就是串行**的，普通脚本根本不会有两个 goroutine
// 同时摸同一个 Environment。但 start() 会派生真正的 goroutine，此时环境锁必须生效。
//
// 所以 Environment 的读写锁按这个标志决定是否真的加：
//   - 单线程（绝大多数情况）：parallelDepth == 0，跳过锁，省掉 RWMutex 的全部开销
//   - 有并行任务：锁照常工作，语义不变
//
// 注意这是「全局」标志而不是 per-goroutine：它偏保守——只要有任何并行任务存在，
// 所有环境都加锁。宁可多加点锁，也不能在并行时漏锁。
var parallelDepth atomic.Int32

// EnterParallel / ExitParallel 由 start() 的并行分支成对调用。
// Enter 之后环境锁才开始真正加锁，Exit 之后恢复无锁快路径。
func EnterParallel() { parallelDepth.Add(1) }
func ExitParallel()  { parallelDepth.Add(-1) }

// InParallel 报告当前是否存在并行任务。环境锁据此决定走不加锁的快路径。
func InParallel() bool { return parallelDepth.Load() > 0 }

// AcquireGIL 获取解释器锁。任务开始执行脚本前调用。
func AcquireGIL() {
	gil.Lock()
	gilHeld.Store(true)
}

// ReleaseGIL 释放解释器锁。任务执行完毕或进入阻塞操作前调用。
// 若 GIL 未持有则静默返回（安全释放）。
func ReleaseGIL() {
	if gilHeld.CompareAndSwap(true, false) {
		gil.Unlock()
	}
}

// TryReleaseGIL 尝试释放 GIL。返回是否真的释放了（即之前持有）。
//
// 用途：runParallel 派生子任务时，只有当**调用方持有 GIL** 时才让出，
// 否则不需要释放。子任务结束后只在让出过的情况下才重新获取。
// 这避免了「调用方没持锁但 runParallel 仍 AcquireGIL 导致锁泄漏」的问题。
func TryReleaseGIL() bool {
	if gilHeld.CompareAndSwap(true, false) {
		gil.Unlock()
		return true
	}
	return false
}

// ⚠️ 阻塞操作的正确写法：
//
//	object.ReleaseGIL()
//	defer object.AcquireGIL()
//	... 真正的阻塞调用（sleep / http / 文件读写 / 等待子进程）...
//
// 只包住**真正阻塞**的那一段，不要把整个 builtin 包进去 ——
// 否则参数校验等纯 CPU 部分也会让出，增加无谓的切换。
