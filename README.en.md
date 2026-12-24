<div align="center">

<img src="docs/logo.png" width="180" alt="Chronospp logo">

# Chronospp

**A scripting language that can travel back in time**

*Variables remember their history · Transactions roll back · Point-in-time snapshots*

*C++ syntax · Python expressiveness · C++-grade type system*

<br/>

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Build Status](https://img.shields.io/github/actions/workflow/status/polear234/chronospp/release.yml?branch=main)](https://github.com/polear234/chronospp/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/polear234/chronospp)](https://goreportcard.com/report/github.com/polear234/chronospp)
[![Version](https://img.shields.io/badge/version-2.4.0-3ddcae.svg)]()
[![Go Version](https://img.shields.io/badge/go-1.21%2B-00ADD8.svg)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-android%20%7C%20linux%20%7C%20macos%20%7C%20windows-lightgrey.svg)]()

[![Lines](https://img.shields.io/badge/code-11k%20lines-informational.svg)]()
[![Deps](https://img.shields.io/badge/dependencies-zero-success.svg)]()

[中文](README.md) ｜ **English**

</div>

---

> 📚 **Online documentation**: [https://polear234.github.io/doc/](https://polear234.github.io/doc/)
> `chpp` and `chmm` default to English; set `CHPP_LANG=zh` for the Chinese `chpp` interface.

## 🕐 Core feature: variable time travel

This is what sets Chronospp apart from other scripting languages — **every assignment is recorded, and you can go back to any point**.

```chronos
make traveller int hp = 100

hp = 80        // take damage
hp = 30        // badly hurt
print(hp)      // 30

hp.rollback()  // rewind
print(hp)      // 80

hp.rollback()
print(hp)      // 100
```

It is not an undo stack for the program — **each variable carries its own history**. Debugging, simulation and state rollback no longer need hand-written backups.

---

## 🔄 Transactional snapshots

Break something and it repairs itself: `withSnapshot` restores automatically when the callback returns.

```chronos
withSnapshot(fn() {
    player.hp = 0
    inventory.clear()
})   // everything is back to how it was
```

---

## ⛓️ Pipe operator

```chronos
[1, 2, 3, 4]
    |> filter(fn(x) { x % 2 == 0 })
    |> map(fn(x) { x * x })
    |> print()          // [4, 16]
```

---

## 📦 Installation

Prebuilt binaries for every platform are on the
[releases page](https://github.com/polear234/chronospp/releases), or use the
[download page](https://polear234.github.io/chronospp/).

> Downloads from mainland China are often slow. Prefix any release URL with
> `https://gh-proxy.com/` to speed it up.

### Windows

```powershell
# Standalone exe — no installation needed
chpp-windows-amd64.exe version

# Or the MSI installer
msiexec /i chpp-2.4.0-windows-amd64.msi
```

### Linux

```bash
# Debian / Ubuntu
sudo dpkg -i chpp_2.4.0_amd64.deb

# Or a plain binary
chmod +x chpp-linux-amd64
./chpp-linux-amd64 version
```

### macOS

```bash
chmod +x chpp-darwin-arm64     # Apple Silicon
# chmod +x chpp-darwin-amd64   # Intel
./chpp-darwin-arm64 version
```

### Android

The APK ships a full editor that can compile scripts into APKs on the device.
See `chronos-ide-2.4.0.apk` on the releases page.

### Build from source

```bash
git clone https://github.com/polear234/chronospp
cd chronospp
go build -o chpp .
go build -o chmm ./cmd/chmm
go test ./...
```

Requires Go 1.21 or newer. The only dependency is `github.com/ebitengine/purego`.

---

## 🚀 Your first program

```chronos
make traveller int hp = 100
make name = "小林"

print("Hello, ${name}!")

hp = 50
print("hp is now ${hp}")

hp.rollback()
print("after rollback: ${hp}")   // 100
```

```bash
chpp run hello.chpp
```

---

## 📦 Packages &amp; chmm

`chmm` is a pip-style package manager for Chronospp (English CLI by default). The legacy `chpp install/uninstall/packages/search/info/freeze/pack` commands remain available as aliases.

```bash
chmm --install string                    # install from the official repository
chmm --install ./mypkg.chm               # install a local archive
chmm --install https://example.com/a.chm # install from a URL
chmm --list                              # list installed packages
chmm --search json                       # search the repository
chmm --info string                       # package details
chmm --update string                     # update one package
chmm --update                            # update all packages
chmm --remove string                     # remove a package
chpp pack ./mypkg -o out.chm             # build a .chm from a directory
```

A `.chm` file is a ZIP archive (legacy tar.gz archives are still accepted) whose **root must contain `chm.json`**:

```json
{
  "name": "mypkg",
  "import": "mypkg",
  "version": [1, 0, 0],
  "main": ["main/mypkg.chpp"],
  "requires": ["json"],
  "descriptions": ["README.md"]
}
```

`name` is the package id; `import` is the module name used by `import "..."` and the install directory name; `main[0]` is the entry file (other `main` files remain available by path); `requires` lists dependency package names; `descriptions` lists Markdown docs files. `version` is an integer array (normalized to `"1.0.0"`). Legacy string `version`, string `main`, and object `requires` with version constraints remain accepted. `chpp pack` now writes ZIP archives. Packages install to `~/.chronos/packages/<import>`. The default repository is [chronospp-packages](https://github.com/polear234/chronospp-packages); override it with `CHMM_REPO` or the install directory with `CHMM_PACKAGES_DIR`. See the [packages guide](https://polear234.github.io/doc/packages/) and [docs/MODULES.md](docs/MODULES.md).

---

## 🌟 Feature list

| Area | What you get |
|------|--------------|
| Core | Variable time travel, transactional snapshots |
| Types | Optional strong typing, implicit conversion, pointers, interfaces |
| Functions | First-class functions, closures, arrow functions, function `else` |
| OOP | Classes, inheritance, methods |
| Control flow | `if`/`elif`/`else`, `while`/`for`, loop `else`, pattern matching |
| Errors | `try`/`catch`/`throw`, precise error messages with line and column |
| Concurrency | Real parallelism with `parallel` |
| AOT | `chpp aot` transpiles a script to Go and builds a native executable (no interpreter runtime; near-complete parity with the interpreter; `--target` cross-compilation) |
| Self-developed C backend | `chpp cbe` lowers through a typed IR to C; Windows builds bundle TinyCC so no C compiler install is needed (no Go toolchain; `--target` for the host target only; see [docs/BACKEND.md](docs/BACKEND.md)) |
| Modules &amp; packages | `import`/`export`, built-in modules, and `chmm` package manager for ZIP `.chm` packages with `chm.json` (`main`/`requires`/`descriptions` arrays) |
| Tooling | test, lint, fmt, doc, bench, impact, record/replay, profile, migrate, deps, explain, diff, watch, stats |
| Editors | Chronospp Studio (Win32 + GTK3), Android IDE, VSCode extension |
| FFI | Call native dynamic libraries |
| i18n | Unicode identifiers (Chinese, Japanese, Russian…), bilingual CLI |

---

## 🚀 AOT compilation (native executables)

`chpp aot` transpiles a `.chpp` script to Go and compiles it with a Go toolchain into a **native executable** (Ahead-Of-Time). The output does not need the `chpp` interpreter and does not embed the script.

```bash
chpp aot app.chpp                  # writes app (app.exe on Windows)
chpp aot app.chpp -o app.exe       # choose the output file
chpp aot app.chpp --emit-go out.go # keep the generated Go source
chpp aot app.chpp --target linux/amd64 -o app-linux  # cross-compile (Go toolchain)
chpp aot app.chpp --target windows arm64 -o app.exe  # "windows arm64" form also accepted
```

- **No manual Go install required**: if no Go toolchain is found, the first run downloads the official Go 1.23.5 into `~/.chronos/toolchains/` (~80 MB, SHA-256 verified) and reuses it afterwards. You can also point `CHPP_GO` at an existing `go`, use a system `go` from `PATH`/`GOROOT`, or pass `--no-download` to disable downloads; `CHPP_TOOLCHAINS_DIR` overrides the managed cache directory
- Supports the language features of the interpreter: types/variables, functions/closures/overloads, classes/interfaces, exceptions, time travel, concurrency (`start`/`close`), global builtins, and modules (`json`/`crypto`/`math`/`fs`/`os`/`test`/`stream`/`requests`/`server`/`process`/`ui`/`ffi`; platform notes in the docs)
- Runtime error messages, line numbers and call stacks match the interpreter and are catchable with `try/catch`
- Known gaps (local-module re-import state independence, yielding to other blocking builtins in `start()` tasks, error values as binary arithmetic operands, etc.) and the full checklist are in [docs/AOT.md](docs/AOT.md) and [docs/AOT_PARITY.md](docs/AOT_PARITY.md)
- `chpp build` remains the "interpreter + embedded script" bundle (encrypted by default); use `chpp aot` when you want a real native binary
- **Self-developed C backend**: `chpp cbe app.chpp` uses a separate typed IR → C runtime path (no Go toolchain); Windows builds bundle TinyCC and extract it on first use, while Linux/macOS use a system tcc/gcc/clang; `chpp cbe --target <os> [arch]` accepts only the current host target (use `chpp aot` for cross-target builds); see [docs/BACKEND.md](docs/BACKEND.md) for the supported subset and limits

---

## 📖 Syntax at a glance

### Variables and types

```chronos
make x = 42                 // inferred
make int y = 42             // explicit
make traveller int hp = 100 // history-tracked
const PI = 3.14159
```

### Control flow

```chronos
if x > 10 {
    print("big")
} elif x > 5 {
    print("medium")
} else {
    print("small")
}

for i in 0..10 {
    print(i)
}

while x > 0 {
    x = x - 1
}
```

### Functions and closures

```chronos
fn add(a, b) {
    return a + b
}

make double = fn(x) { x * 2 }        // arrow function
make makeCounter = fn() {
    make count = 0
    return fn() {
        count = count + 1
        return count
    }
}
```

### Classes and inheritance

```chronos
class Animal {
    make name = ""

    fn __init(name) {
        this.name = name
    }

    fn speak() {
        return "..."
    }
}

class Dog extends Animal {
    fn speak() {
        return "Woof!"
    }
}
```

### Time travel

```chronos
make traveller int score = 0

score = 10
score = 20
score = 30

score.rollback()        // 20
score.rollback()        // 10
score.rollback(2)       // go back two steps at once
score.snapshot()        // mark a point you can return to
score.restore()
```

### Parallel

```chronos
make tasks = [
    fn() { return slowA() },
    fn() { return slowB() },
]
make results = parallel(tasks)
```

---

## 💻 Command line

```
chpp                              Start the interactive REPL
chpp run <file.chpp>              Run a script file
chpp run -                        Read and run source from stdin
chpp build <file.chpp>            Compile into a standalone executable
chpp build <f.chpp> -p <path>     Compile to a given path (file or dir)
chpp build <file.chpp> -o <name>  Compile with a custom output name
chpp aot <file.chpp> [-o <out>]   AOT-transpile to Go and build a native binary (needs Go)
chpp aot <file.chpp> --emit-go <file.go>  Keep the generated Go source
chpp cbe <file.chpp> [-o <out>]   Experimental self-developed C backend (typed IR -> C; bundled TinyCC on Windows)
chpp cbe <file.chpp> --emit-c <file.c>  Keep the generated C source
chpp aot <file.chpp> --target <os> [arch]  Cross-compile a native binary
chpp cbe <file.chpp> --target <os> [arch]  Select a target (host target only)
chpp serve [dir] [-p port]        Serve a directory over HTTP
chpp upgrade [--check]            Update to the latest release
```

Package manager:

```
chmm --install <name|URL|.chm>    Install a package
chmm --remove <name>              Remove a package
chmm --update [name]              Update all or one package
chmm --list                       List installed packages
chmm --search [keyword]           Search the repository
chmm --info <name>                Show package details
chpp pack <dir> -o out.chm        Build a .chm package
```

Engineering tools:

```
chpp impact <file:line>           Analyze change impact (callers + tests)
chpp record <file.chpp>           Record a run (deterministic replay)
chpp replay <file.chpprec>        Replay a recorded run
chpp run --profile <file.chpp>    Profile function timings
chpp migrate --check <file.sql>   Check SQL migration risks
chpp deps --health                Dependency health report
chpp explain <file.chpp>          Explain what the script does
chpp diff <old> <new>             Semantic diff between two versions
chpp watch <file.chpp>            Re-run on file changes
chpp stats <dir>                  Code statistics & complexity
```

Development:

```
chpp test <file|dir>              Run tests (import "test")
chpp lint <file|dir>              Static checks
chpp fmt <file|dir> [-w]          Format code
chpp doc <file|dir>               Generate API docs from /// comments
chpp bench <a> <b> [-n N]         Benchmark / compare
chpp check-upgrade <dir>          Check upgrade compatibility
chpp pack-standalone <f> [-o]     Bundle script + deps into one file
chpp unpack <binary> [-o]         Restore source from a build output
```

`chpp` and `chmm` default to English. Set `CHPP_LANG=zh` for the Chinese `chpp` interface:

```bash
CHPP_LANG=zh chpp help     # Chinese
chpp help                  # English (default)
```

---

## 🧰 Built-in modules

| Module | Contents |
|--------|----------|
| `json` | `parse`, `stringify` |
| `fs` | `read`, `write`, `exists`, `remove`, `list`, `mkdir`, `base`, `dir`, `ext`, `abs`, `join` |
| `crypto` | `sha256`, `md5`, `base64Encode`, `base64Decode`, `randomBytes` |
| `stream` | `prints`, `inputs` (streaming I/O) |
| `test` | Assertions for `chpp test` |

> String operations are **methods**, not global functions: use `x.trim().upper()`,
> not `upper(trim(x))`. Hashing likewise: `h.has(k)`, not `has(h, k)`.

---

## ⚠️ Known limitations

These are deliberate design choices, not bugs:

| Limitation | Notes |
|------------|-------|
| No regex library | Use `ffi` or an external command instead |
| `import` has no cache | Modules re-execute on every import |
| `match` is value-only | No destructuring or guards |
| `chpp build` output ≈ interpreter size | `build` bundles the interpreter and script (~10 MB); use `chpp aot` for a native binary (needs Go) |
| Snapshots are shallow | Array snapshots record length only |
| Encryption is obfuscation | The key lives inside the binary |

---

## 🛠 Project layout

```
chronospp/
├── main.go           CLI entry and command dispatch
├── aot.go            AOT transpiler (Chronospp → Go)
├── aot_runtime.txt   Go runtime template embedded into generated programs
├── token/            Token types
├── lexer/            Lexer
├── ast/              AST nodes
├── parser/           Parser
├── object/           Runtime object types
├── interpreter/      Evaluator, builtins, stdlib
├── repl/             Interactive REPL
├── docs/             Docs and the download page
└── examples/         Sample scripts
```

The Android IDE (WebView + WASM) source lives in the `android/` directory of the
[chronospp-studio](../chronospp-studio) repository; the `package-android` job in this
repository checks out `chronospp-studio` and builds the APK on release.

---

## 🤝 Contributing

1. `go test ./...` must pass before you commit.
2. New builtins go in `interpreter/builtins.go`; new language features touch
   `token` → `lexer` → `ast` → `parser` → `interpreter`.
3. Version numbers live in five places plus the manifest `versionCode` — keep
   them in sync.
4. Use `/root/gosdk/bin/go` if you build on the reference Android setup.

---

## 📄 License

MIT — see [LICENSE](LICENSE).

---

*Chinese documentation: [README.md](README.md)*
