// goserver —— 对照组：用 Go 原生写一个回报
//
// 这是「如果用 C++/Go 这类编译型语言写同样的接口」的参照。
// 同一个 JSON 文件、同样的读写逻辑、同样返回 JSON。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
)

var mu sync.Mutex

type Todo struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

const dbFile = "todos_go.json"

func load() []Todo {
	b, err := os.ReadFile(dbFile)
	if err != nil || len(b) == 0 {
		return []Todo{}
	}
	var out []Todo
	json.Unmarshal(b, &out)
	return out
}

func save(v []Todo) {
	b, _ := json.Marshal(v)
	os.WriteFile(dbFile, b, 0644)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func main() {
	http.HandleFunc("/api/todos", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			mu.Lock()
			items := load()
			mu.Unlock()
			writeJSON(w, 200, map[string]interface{}{"items": items, "count": len(items)})

		case "POST":
			var body struct {
				Title string `json:"title"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, 400, map[string]string{"error": "bad json"})
				return
			}
			mu.Lock()
			items := load()
			maxID := 0
			for _, t := range items {
				if t.ID > maxID {
					maxID = t.ID
				}
			}
			item := Todo{ID: maxID + 1, Title: body.Title}
			items = append(items, item)
			save(items)
			mu.Unlock()
			writeJSON(w, 201, item)
		}
	})

	http.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]interface{}{"ok": true, "version": "1.0.0"})
	})

	fmt.Println("Go 对照服务启动在 :18082")
	http.ListenAndServe(":18082", nil)
}
