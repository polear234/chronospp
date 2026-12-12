// bench_http.go —— 对 Chronospp CRUD 服务做压力测试
//
// 用法: go run bench_http.go <base-url> <并发数> <总请求数>
// 例:   go run bench_http.go http://localhost:18081 10 2000
package main

import (
	"encoding/json"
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
	base := "http://localhost:18081"
	conc := 10
	total := 1000
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	if len(os.Args) > 2 {
		conc, _ = strconv.Atoi(os.Args[2])
	}
	if len(os.Args) > 3 {
		total, _ = strconv.Atoi(os.Args[3])
	}

	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        conc * 2,
			MaxIdleConnsPerHost: conc * 2,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	fmt.Printf("目标: %s\n", base)
	fmt.Printf("并发: %d   总请求: %d\n", conc, total)
	fmt.Println("----------------------------------------")

	// 预热
	for i := 0; i < 10; i++ {
		resp, err := client.Get(base + "/api/todos")
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}

	var wg sync.WaitGroup
	latencies := make([]time.Duration, 0, total)
	var latMu sync.Mutex
	var okCount, errCount int64
	var cntMu sync.Mutex

	jobs := make(chan int, total)
	for i := 0; i < total; i++ {
		jobs <- i
	}
	close(jobs)

	start := time.Now()
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				t0 := time.Now()
				resp, err := client.Get(base + "/api/todos")
				if err != nil {
					cntMu.Lock()
					errCount++
					cntMu.Unlock()
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				d := time.Since(t0)

				latMu.Lock()
				latencies = append(latencies, d)
				latMu.Unlock()

				cntMu.Lock()
				if resp.StatusCode == 200 {
					okCount++
				} else {
					errCount++
				}
				cntMu.Unlock()
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	pct := func(p float64) time.Duration {
		if len(latencies) == 0 {
			return 0
		}
		idx := int(float64(len(latencies)) * p)
		if idx >= len(latencies) {
			idx = len(latencies) - 1
		}
		return latencies[idx]
	}

	var sum time.Duration
	for _, d := range latencies {
		sum += d
	}
	avg := time.Duration(0)
	if len(latencies) > 0 {
		avg = sum / time.Duration(len(latencies))
	}

	fmt.Printf("成功: %d   失败: %d\n", okCount, errCount)
	fmt.Printf("总耗时: %.2f 秒\n", elapsed.Seconds())
	fmt.Printf("QPS: %.1f\n", float64(total)/elapsed.Seconds())
	fmt.Println("----------------------------------------")
	fmt.Printf("平均延迟: %.2f ms\n", float64(avg.Microseconds())/1000.0)
	fmt.Printf("P50:      %.2f ms\n", float64(pct(0.50).Microseconds())/1000.0)
	fmt.Printf("P90:      %.2f ms\n", float64(pct(0.90).Microseconds())/1000.0)
	fmt.Printf("P99:      %.2f ms\n", float64(pct(0.99).Microseconds())/1000.0)
	fmt.Printf("最快:     %.2f ms\n", float64(latencies[0].Microseconds())/1000.0)
	fmt.Printf("最慢:     %.2f ms\n", float64(latencies[len(latencies)-1].Microseconds())/1000.0)

	// 顺便测一个写请求的真实开销（新增一条）
	payload := `{"title":"bench"}`
	t0 := time.Now()
	resp, err := client.Post(base+"/api/todos", "application/json", jsonReader(payload))
	if err == nil {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		fmt.Printf("\n写请求（POST 一条）: %.2f ms\n", float64(time.Since(t0).Microseconds())/1000.0)
	}
}

func jsonReader(s string) io.Reader {
	return &stringReader{s: s}
}

type stringReader struct {
	s string
	i int
}

func (r *stringReader) Read(p []byte) (int, error) {
	if r.i >= len(r.s) {
		return 0, io.EOF
	}
	n := copy(p, r.s[r.i:])
	r.i += n
	return n, nil
}

var _ = json.Marshal
