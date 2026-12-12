# 待办清单 —— Chronospp 全栈示例

一个完整的 CRUD 应用，**后端和前端都是 Chronospp 生态**，用来验证「Chronospp 能不能做 Web 服务」。

## 跑起来

```bash
cd examples/todo
chpp run todo_server.chpp
```

然后浏览器打开 **http://localhost:18081**

数据存在 `todos.json`（自动创建，已加进 `.gitignore`）。

## 有什么

| 文件 | 作用 |
|---|---|
| `todo_server.chpp` | 后端：5 个 API + 静态文件服务 |
| `index.html` | 前端：单页应用，`fetch` 调接口 |
| `bench_http.go` | 压测工具，测 QPS 和延迟分布 |

## API

```
GET    /api/todos          列出全部
GET    /api/todos/:id      取一条
POST   /api/todos          新建 {"title": "..."}
PUT    /api/todos/:id      更新 {"title"?, "done"?}
DELETE /api/todos/:id      删除
GET    /api/health         健康检查
```

## 试一下

```bash
# 新建
curl -X POST http://localhost:18081/api/todos \
  -H 'Content-Type: application/json' \
  -d '{"title":"买白米饭"}'

# 列表
curl http://localhost:18081/api/todos

# 勾选
curl -X PUT http://localhost:18081/api/todos/1 \
  -H 'Content-Type: application/json' \
  -d '{"done":true}'

# 删除
curl -X DELETE http://localhost:18081/api/todos/1
```

## 压测

```bash
cd examples/todo
go mod init bench
go build -o bench.exe bench_http.go

# 并发 10，1000 个请求
./bench.exe http://localhost:18081 10 1000
```

## 性能

实测结果和边界分析写在 **[docs/FULLSTACK.md](../../docs/FULLSTACK.md)**。

一句话结论：**QPS 在 850–880 见顶**，适合内部小工具，不适合高并发服务。

## 这个例子用到的 server API

Chronospp 2.5.0 给 `server` 模块加了带请求上下文的写法：

```chronos
// 处理函数能拿到 method / path / query / headers / params / body
server.getx("/api/todos/:id", fn(ctx) {
    make id = ctx["params"]["id"]
    make q  = ctx["query"]           // 查询串
    make h  = ctx["headers"]         // 请求头（键名小写）
    make b  = ctx["body"]            // 请求体字符串

    return {
        "status": 200,
        "headers": {"Content-Type": "application/json; charset=utf-8"},
        "body": {"id": id}
    }
})
```

旧的 `server.get(path, fn())` 写法不带参数，仍然可用，两种写法不冲突。
