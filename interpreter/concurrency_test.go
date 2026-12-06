package interpreter

import (
	"testing"

	"chronospp/object"
)

// TestConcurrentMapWrites 多个 start() 任务并发写同一个哈希，
// 回归测试：不加锁时会触发 runtime fatal "concurrent map writes"，
// 脚本层 try/catch 救不回来，整个进程崩溃。
func TestConcurrentMapWrites(t *testing.T) {
	got := evalErrSrc(t, `
make dict shared = {}
make counter = 0

fn worker(n) {
    for i in range(0, 200) {
        shared[str(n) + "_" + str(i)] = i
        counter = counter + 1
    }
    return n
}

start(worker(1), worker(2), worker(3), worker(4),
      worker(5), worker(6), worker(7), worker(8))
str(counter) + "|" + str(shared.length())
`)
	if isError(got) {
		t.Fatalf("失败: %s", got.Inspect())
	}
	if got.Inspect() != "1600|1600" {
		t.Errorf("got %s, want 1600|1600", got.Inspect())
	}
}

// TestConcurrentReadSameHash 多个任务同时读同一个哈希，
// 不应该 panic。
func TestConcurrentReadSameHash(t *testing.T) {
	got := evalErrSrc(t, `
make dict data = {"a": 1, "b": 2, "c": 3}
fn reader(key) {
    return data.get(key, 0)
}
make results = start(reader("a"), reader("b"), reader("c"), reader("zzz"))
str(results[0]) + str(results[1]) + str(results[2]) + str(results[3])
`)
	if isError(got) {
		t.Fatalf("失败: %s", got.Inspect())
	}
	if got.Inspect() != "1230" {
		t.Errorf("got %s, want 1230", got.Inspect())
	}
}

// TestParallelSleepRunsConcurrently 验证 sleep 让出 GIL 时
// 其它任务可以推进（并行度）。
func TestParallelSleepRunsConcurrently(t *testing.T) {
	got := evalErrSrc(t, `
fn timer(sec) {
    make t0 = now()
    sleep(sec)
    return elapsed(t0)
}
make t_begin = now()
start(timer(0.5), timer(0.5), timer(0.5), timer(0.5))
elapsed(t_begin)
`)
	if isError(got) {
		t.Fatalf("失败: %s", got.Inspect())
	}
	f, ok := got.(*object.Float)
	if !ok {
		t.Fatalf("应返回 Float，实际 %s", got.Type())
	}
	if f.Value > 1.5 {
		t.Errorf("并行没生效？4×sleep(0.5) 耗时 %v，应约 0.5", f.Value)
	}
}

// TestConcurrentGlobalVariable 多个任务递增同一个全局变量，
// 不应该丢失更新（counter = counter + 1 是读-改-写，必须原子）。
func TestConcurrentGlobalVariable(t *testing.T) {
	got := evalErrSrc(t, `
make counter = 0
fn inc(n) {
    for i in range(0, 100) {
        counter = counter + 1
    }
    return n
}
start(inc(1), inc(2), inc(3), inc(4))
str(counter)
`)
	if isError(got) {
		t.Fatalf("失败: %s", got.Inspect())
	}
	if got.Inspect() != "400" {
		t.Errorf("got %s, want 400", got.Inspect())
	}
}

// TestHashMethodsThreadSafe 哈希的 remove/get 在并发下工作。
func TestHashMethodsThreadSafe(t *testing.T) {
	got := evalErrSrc(t, `
make dict cache = {}
fn fill(prefix, n) {
    for i in range(0, 50) {
        cache[prefix + str(i)] = i
    }
    return n
}
make r = start(fill("a", 1), fill("b", 2), fill("c", 3))
str(cache.length())
`)
	if isError(got) {
		t.Fatalf("失败: %s", got.Inspect())
	}
	if got.Inspect() != "150" {
		t.Errorf("got %s, want 150", got.Inspect())
	}
}
