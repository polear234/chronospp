// scripts/wasm-smoke.js —— 在 node 里跑 WASM 版 chpp 的冒烟测试
//
// 用法：
//   GOOS=js GOARCH=wasm go build -o /tmp/chronos.wasm .
//   node scripts/wasm-smoke.js /tmp/chronos.wasm scripts/wasm-smoke.chpp
//
// 它做的事：
//   1. 加载 wasm_exec.js（从 GOROOT 的 misc/wasm 找，或 android asset）
//   2. 启动 chronos.wasm，注册 chronosRun / chronosFinished / chronosStream
//   3. 用同步 XMLHttpRequest 的假实现模拟浏览器请求
//   4. 执行目标脚本，等 chronosFinished 回调，失败或超时退出码非 0
const fs = require('fs');
const path = require('path');
const os = require('os');
const { execFileSync } = require('child_process');

const wasmPath = process.argv[2];
const srcFile = process.argv[3];
if (!wasmPath || !srcFile) {
  console.error('usage: node scripts/wasm-smoke.js <chronos.wasm> <script.chpp>');
  process.exit(1);
}

function findWasmExec() {
  // 1) 通过 go env GOROOT 找
  try {
    const gopath = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
    const p = path.join(gopath, 'misc', 'wasm', 'wasm_exec.js');
    if (fs.existsSync(p)) return p;
  } catch (_) {}
  // 2) 仓库里 android 资产带了一份
  const repo = path.resolve(__dirname, '..');
  const p2 = path.join(repo, 'android', 'app', 'src', 'main', 'assets', 'wasm_exec.js');
  if (fs.existsSync(p2)) return p2;
  throw new Error('wasm_exec.js not found (set GOROOT or keep android asset)');
}

const code = fs.readFileSync(findWasmExec(), 'utf8');
eval(code);
const go = new Go();
const wasmBytes = fs.readFileSync(wasmPath);

let streamed = '';
let finished = null;
globalThis.chronosStream = (t) => { streamed += t; };
globalThis.chronosFinished = (j) => { finished = JSON.parse(j); };
globalThis.chronosFiles = {};
globalThis.prompt = () => '';
globalThis.askInput = () => {};

// Node 没有 XMLHttpRequest，用假实现模拟同步请求，验证 requests 模块的调用路径。
class FakeXHR {
  constructor() {
    this._headers = {};
    this._respHeaders = 'content-type: application/json\r\nx-test: ok\r\n';
    this.status = 0;
    this.responseText = '';
  }
  open(method, url, async) { this._method = method; this._url = url; this._async = async; }
  setRequestHeader(k, v) { this._headers[k] = v; }
  send(body) {
    this._body = body;
    if (this._url.endsWith('/api/json')) {
      this.status = 200;
      this.responseText = JSON.stringify({ hello: 'world', n: 42, list: [1, 2] });
    } else {
      this.status = 200;
      this.responseText = JSON.stringify({
        method: this._method, url: this._url, headers: this._headers, body: body || ''
      });
    }
  }
  getAllResponseHeaders() { return this._respHeaders; }
}
globalThis.XMLHttpRequest = FakeXHR;

const src = fs.readFileSync(srcFile, 'utf8');

WebAssembly.instantiate(wasmBytes, go.importObject).then(async (result) => {
  go.run(result.instance);
  await new Promise(r => setTimeout(r, 300));
  globalThis.chronosRun(src);
  const deadline = Date.now() + 10000;
  while (finished === null && Date.now() < deadline) {
    await new Promise(r => setTimeout(r, 50));
  }
  if (finished === null) {
    console.error('TIMEOUT: chronosFinished not called');
    process.exit(2);
  }
  if (finished.error) {
    console.error('SCRIPT ERROR:\n' + finished.error);
    console.error('STREAM:\n' + streamed);
    process.exit(1);
  }
  const expected = 'wasm-smoke OK';
  if (!streamed.includes(expected)) {
    console.error('UNEXPECTED OUTPUT:\n' + streamed);
    process.exit(1);
  }
  console.log('STREAM:\n' + streamed);
  console.log('RESULT: PASS');
  process.exit(0);
}).catch(e => { console.error('BOOT ERROR', e); process.exit(3); });
