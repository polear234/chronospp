package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCBackendRequestsExample(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/get", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "ua=%s|q=%s", r.Header.Get("User-Agent"), r.URL.Query().Get("q"))
	})
	mux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"a": 1, "b": []any{"x", true}})
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"method": r.Method, "body": string(b),
			"ct": r.Header.Get("Content-Type"), "x": r.Header.Get("X-Test"),
		})
	})
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0, 1, 2, 3, 255})
	})
	mux.HandleFunc("/404", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	dir := t.TempDir()
	dlPath := filepath.ToSlash(filepath.Join(dir, "dl.bin"))
	dlBad := filepath.ToSlash(filepath.Join(dir, "dl_bad.bin"))
	tmpl := `import "requests"
import "os"
let base = "__BASE__"
let r = requests.get(base + "/get?q=" + requests.quote("a b"))
print(r["status"], r["ok"], r["url"], r["text"], type(r["headers"]))
print(r["headers"]["content-type"])
let p = requests.post(base + "/echo", {"k": 1}, {"X-Test": "yes"})
print(p["status"], p["text"])
let p2 = requests.post(base + "/echo", "raw body")
print(p2["text"])
let pu = requests.put(base + "/echo", "put-data", {"X-Test": "u"})
print(pu["text"])
let dlr = requests.delete(base + "/echo")
print(dlr["status"], dlr["text"])
let hd = requests.head(base + "/get")
print(hd["status"], hd["text"] == "")
let j = requests.getJson(base + "/json")
print(type(j), j["a"], j["b"])
print(requests.download(base + "/bin", "__DL__"))
print(os.readBinary("__DL__"))
os.remove("__DL__")
try { requests.download(base + "/404", "__DLBAD__") } catch (e) { print("404:", e) }
try { requests.get() } catch (e) { print("noarg:", e) }
try { requests.get("http://[::1") } catch (e) { print("badurl:", e) }
print(requests.quote("a b&c=d/中文"))
`
	script := strings.NewReplacer("__BASE__", srv.URL, "__DLBAD__", dlBad, "__DL__", dlPath).Replace(tmpl)
	srcPath := filepath.Join(dir, "requests_probe.chpp")
	if err := os.WriteFile(srcPath, []byte(script), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	cbeCompareScript(t, srcPath)
}
