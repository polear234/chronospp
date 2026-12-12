// bench_multi.go —— 多进程吞吐对比
//
// 前提：先用 run_multi.ps1 起好 N 个进程，本工具只负责压测。
// 用法: bench_multi.exe <并发> <总请求> <端口1> [端口2] ...
//
// 自动在给定端口间轮询，模拟负载均衡。
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Println("用法: bench_multi.exe <并发> <总请求> <端口...>")
		return
	}
	conc, _ := strconv.Atoi(os.Args[1])
	total, _ := strconv.Atoi(os.Args[2])

	var bases []string
	for _, a := range os.Args[3:] {
		bases = append(bases, "http://localhost:"+a)
	}
	fmt.Printf("目标: %d 个进程 %v\n", len(bases), bases)
	fmt.Printf("并发: %d   总请求: %d\n", conc, total)
	fmt.Println("----------------------------------------")

	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        conc * 4,
			MaxIdleConnsPerHost: conc * 2,
		},
	}

	// 预热：每个端口 5 次
	for _, b := range bases {
		for i := 0; i < 5; i++ {
			if r, e := client.Get(b + "/api/health"); e == nil {
				io.Copy(io.Discard, r.Body)
				r.Body.Close()
			}
		}
	}

	var mu sync.Mutex
	lat := make([]time.Duration, 0, total)
	okN, errN := 0, 0

	per := total / conc
	var wg sync.WaitGroup
	start := time.Now()
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			base := bases[w%len(bases)]
			for i := 0; i < per; i++ {
				t0 := time.Now()
				r, err := client.Get(base + "/api/todos")
				if err != nil {
					mu.Lock()
					errN++
					mu.Unlock()
					continue
				}
				io.Copy(io.Discard, r.Body)
				r.Body.Close()
				d := time.Since(t0)
				mu.Lock()
				lat = append(lat, d)
				if r.StatusCode == 200 {
					okN++
				} else {
					errN++
				}
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	el := time.Since(start)

	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	pct := func(p float64) float64 {
		if len(lat) == 0 {
			return 0
		}
		i := int(float64(len(lat)) * p)
		if i >= len(lat) {
			i = len(lat) - 1
		}
		return float64(lat[i].Microseconds()) / 1000.0
	}

	fmt.Printf("成功 %d / 失败 %d\n", okN, errN)
	fmt.Printf("总耗时: %.2f 秒\n", el.Seconds())
	fmt.Printf("QPS: %.0f\n", float64(okN+errN)/el.Seconds())
	fmt.Printf("P50: %.2f ms   P90: %.2f ms   P99: %.2f ms\n", pct(0.5), pct(0.9), pct(0.99))
}
