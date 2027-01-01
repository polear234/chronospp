<h1 align="center">Chronospp</h1>

<p align="center">
  <strong>A scripting language that can rewind time: variables remember their history, transactions roll back, and scripts compile to native executables.</strong>
</p>

<p align="center">
  <a href="https://polear234.github.io/doc/">polear234.github.io/doc</a>
</p>

<p align="center">
  <img src="docs/logo.png" alt="Chronospp" width="220" />
</p>

---

## What is Chronospp?

Chronospp (Chronos) is a scripting language written in Go that treats state rollback as part of the language: `traveller` variables remember previous values, and transactions and snapshots can restore state when something goes wrong. It ships with an interpreter, a CLI, and the `chmm` package manager, plus two native compilation paths: `chpp aot` transpiles scripts to Go and compiles them, while `chpp cbe` lowers a typed IR to C and compiles that.

Use it for automation scripts, stateful simulations and debugging, or for delivering scripts as standalone executables. The source and examples live in [polear234/chronospp](https://github.com/polear234/chronospp).

## Features

- **Variable time travel** — `make traveller` variables keep up to 100 previous values, with `rollback()`, `history()`, `at(n)`, `changes()`, `step()`, and `reset()`
- **Transactions and snapshots** — `transaction` rolls back variable assignments on errors, `withSnapshot` restores after a callback, `Timeline` provides manual commit/undo, and `mark`/`restore`/`diff` snapshot an environment
- **Two native backends** — `chpp aot` transpiles to Go with `--target` cross-compilation; `chpp cbe` goes from typed IR to a C runtime with no Go toolchain, falling back to bundled TinyCC on Windows
- **Modern scripting syntax** — optional type annotations and implicit conversion, the `|>` pipe operator, closures, arrow functions, pattern matching, loop and function `else` branches, and Unicode identifiers
- **OOP and error handling** — classes, structs, inheritance, `super`, interfaces, generic classes; `try`/`catch`/`finally`/`throw` for runtime errors with line numbers and call stacks
- **Concurrency** — `start()` runs calls in parallel and returns results in argument order; `close(fn)` cancels a running task
- **Modules and packages** — local module files, 12 built-in modules, and the `chmm` package manager for ZIP-based `.chm` packages with `chm.json`
- **Tooling** — REPL, test runner, linter, formatter, doc generator, benchmarks, record/replay, profiler, semantic diff, watcher, stats, and impact analysis

## Tech Stack

- **Language:** [Go](https://go.dev) 1.21+
- **Dependency:** [purego](https://github.com/ebitengine/purego) v0.8.3 for calling native dynamic libraries
- **AOT toolchain:** [Go](https://go.dev/dl/) 1.23.5, downloaded and SHA-256 verified on first use when no local Go is found
- **C backend:** [TinyCC](https://bellard.org/tcc/) 0.9.27 bundled on Windows; system `gcc`, `clang`, or `tcc` on other platforms
- **Package format:** ZIP `.chm` archives with a `chm.json` manifest at the root

## Installation

Prebuilt packages are on [GitHub Releases](https://github.com/polear234/chronospp/releases) and the [download page](https://polear234.github.io/chronospp/). The current stable release is v2.6.0, and releases include `SHA256SUMS.txt` for verification.

| Platform | Main files | Notes |
|---|---|---|
| Windows | `chpp-2.6.0-windows-amd64.msi`, `chpp-2.6.0-windows-amd64.zip`, `chpp-windows-amd64.exe` | MSI installer, portable ZIP, or standalone exe; use the `arm64` files on ARM64 Windows |
| Linux | `chpp_2.6.0_amd64.deb`, `chpp_2.6.0_arm64.deb`, `chpp-linux-amd64`, `chpp-linux-arm64` | Use the `.deb` on Debian/Ubuntu or the single-file binary elsewhere |
| macOS | `chpp-darwin-arm64`, `chpp-darwin-amd64` | Apple Silicon or Intel |
| Android | `chronos-ide-2.6.0.apk`, `chpp-android-arm64` | The APK includes an editor that can build apps on-device |

You can also build from source. This requires Go 1.21 or newer:

```bash
# Clone the repository
git clone https://github.com/polear234/chronospp.git
cd chronospp

# Build the CLI
go build -o chpp .

# Run the test suite
go test ./...
```

The same commands work in PowerShell; on Windows the output is `chpp.exe`. The package manager `chmm` lives in the standalone [chronospp-model-manager](https://github.com/polear234/chronospp-model-manager) repository. When `chpp` starts, it checks for `chmm` and installs the latest release automatically if it is missing; the Windows MSI/portable ZIP and Linux deb packages also include `chmm`. `chpp` uses English CLI output by default; set `CHPP_LANG=zh` for the Chinese interface.

## Usage

Create `hello.chpp`:

```chronos
make traveller int hp = 100
make name = "Chronospp"

print("Hello, ${name}!")
print("HP: ${hp}")

hp = 80
hp = 30
print("HP now: ${hp}")

hp.rollback()
print("After rollback: ${hp}")
```

Run it:

```bash
chpp run hello.chpp
```

The output is:

```text
Hello, Chronospp!
HP: 100
HP now: 30
After rollback: 80
```

Run `chpp` with no script to start the interactive REPL.

## Time Travel and Snapshots

Every successful assignment to a `traveller` variable records the previous value, so you can step back:

```chronos
make traveller int hp = 100
hp = 80
hp = 30
print(hp)        // 30

hp.rollback()
print(hp)        // 80
```

`withSnapshot` takes a list of targets and a callback, and restores them after the callback returns. Arrays restore by truncating to their saved length; dictionaries restore their saved key-value pairs:

```chronos
let arr = [1, 2, 3]

withSnapshot([arr], fn() {
    arr.push(4)
    print(arr)   // [1, 2, 3, 4]
})

print(arr)       // [1, 2, 3]
```

For transaction semantics, use `transaction { ... }`: an error inside the block rolls back assignments to non-`const` variables (a shallow snapshot). `Timeline(arr)` provides manual `commit()`/`undo()`, while `mark()`, `restore(m)`, and `diff(m)` snapshot, restore, and compare the current environment.

## Language Highlights

Variables can use `int`, `float`, `string`, `bool`, `array`, `dict`, or `any` annotations; both `let` and `make` work. Functions are first-class values that can be stored in variables, passed as arguments, or returned from closures:

```chronos
fn add(a, b) {
    return a + b
}

let double = fn(x) { x * 2 }
print(add(2, 3), double(4))   // 5 8
```

Classes support inheritance and `super`, and methods can be called directly:

```chronos
class Animal {
    name = ""
    init(name) {
        this.name = name
    }
    speak() {
        return "..."
    }
}

class Dog extends Animal {
    speak() {
        return "Woof!"
    }
}

let dog = Dog("Rex")
print(dog.name, dog.speak())   // Rex Woof!
```

Errors use `try`/`catch`/`finally`; both thrown values and runtime errors can be caught:

```chronos
try {
    throw "boom"
} catch (e) {
    print("caught:", e)   // caught: boom
} finally {
    print("done")
}
```

The pipe operator turns nested calls into a left-to-right data flow:

```chronos
let squares = [1, 2, 3, 4, 5]
    |> filter(fn(x) { x % 2 == 0 })
    |> map(fn(x) { x * x })

print(squares)   // [4, 16]
```

`start(...)` runs multiple calls in parallel and returns their results in argument order; `close(fn)` cancels a running task:

```chronos
fn task(name) {
    sleep(0.05)
    return name
}

let results = start(task("A"), task("B"))
print(results)   // [A, B]
```

Modules are loaded with `import`. Built-in modules are available directly; local files and packages installed with `chmm` use the same syntax:

```chronos
import "json"
import "math" as m

let data = json.parse("{\"name\":\"Chronospp\"}")
print(data["name"], m.sqrt(16))   // Chronospp 4
```

## Native Compilation

`chpp build` produces an executable with the interpreter and script embedded; it is not native machine code. For native executables there are two paths:

| Command | Output | Needs Go toolchain | Cross-compilation |
|---|---|---|---|
| `chpp build` | Executable with interpreter and script embedded | No | No |
| `chpp aot` | Native executable built by Go | Yes; downloads Go 1.23.5 automatically if missing | Yes, with `--target` |
| `chpp cbe` | Native executable built from C | No | Current host target only |

AOT usage:

```bash
chpp aot app.chpp
chpp aot app.chpp -o app.exe
chpp aot app.chpp --emit-go out.go
chpp aot app.chpp --target linux/amd64 -o app-linux
chpp aot app.chpp --no-download
```

`chpp aot` locates Go automatically; you can point at an existing `go` with `CHPP_GO`, or override the managed toolchain directory with `CHPP_TOOLCHAINS_DIR`. `--no-download` disables automatic downloads.

Self-developed C backend usage:

```bash
chpp cbe app.chpp
chpp cbe app.chpp -o app.exe
chpp cbe app.chpp --emit-c out.c
chpp cbe app.chpp --emit-c-only out.c
chpp cbe app.chpp --cc /path/to/gcc
```

`chpp cbe` does not need a Go toolchain. Compiler selection order is `--cc` → `CHPP_CC` → `gcc`/`clang`/`cc` from `PATH` → common MinGW paths on Windows → `tcc` → bundled or managed TinyCC. Supported features and remaining gaps are documented in [docs/AOT.md](docs/AOT.md), [docs/AOT_PARITY.md](docs/AOT_PARITY.md), and [docs/BACKEND.md](docs/BACKEND.md).

## Packages and Built-in Modules

`chmm` is maintained in [chronospp-model-manager](https://github.com/polear234/chronospp-model-manager). Starting `chpp` checks for `chmm` and installs the latest release when it is missing. `chmm` uses English CLI output by default, and `chmm --install` accepts a package name, a local `.chm` path, or a URL:

```bash
chmm --install string
chmm --install ./mypkg.chm
chmm --list
chmm --search json
chmm --info string
chmm --update
chmm --remove string
chpp pack ./mypkg -o out.chm
```

Packages install to `~/.chronos/packages/<import>`; the default repository is [polear234/chronospp-packages](https://github.com/polear234/chronospp-packages), and `CHMM_REPO` and `CHMM_PACKAGES_DIR` override the repository and install directory. Each `.chm` is a ZIP archive whose root must contain `chm.json`:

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

`main[0]` is the entry file used by `import "<import>"`; other `main` files remain importable by subpath. `requires` lists dependency package names, and `descriptions` lists Markdown documentation files. See [docs/MODULES.md](docs/MODULES.md) for the full format and publishing workflow.

There are 12 built-in modules:

| Module | Purpose |
|---|---|
| `math` | Math functions and constants |
| `json` | JSON parsing, serialization, pretty-printing, and validation |
| `fs` | File, directory, and path operations |
| `os` | Environment variables, working directory, system and binary file operations |
| `crypto` | MD5/SHA/HMAC, streaming `sha256File`, Base64/Hex, and random bytes |
| `stream` | `prints`/`cout <<` output and `inputs >>` input |
| `test` | Test collection and skipping for `chpp test` |
| `requests` | HTTP requests |
| `server` | Simple HTTP server |
| `process` | Subprocess execution |
| `ui` | Declarative UI components rendered to HTML |
| `ffi` | Calling native dynamic libraries |

String operations are usually methods rather than global functions, for example `x.trim().upper()`; hashes use `h.has(k)`. Backend support differs by module; see [docs/AOT_PARITY.md](docs/AOT_PARITY.md) and [docs/BACKEND.md](docs/BACKEND.md).

## CLI Reference

| Command | Purpose |
|---|---|
| `chpp` | Start the interactive REPL |
| `chpp run <file.chpp>` | Run a script; `chpp run -` reads from stdin |
| `chpp build <file.chpp>` | Bundle an executable; supports `-o <name>` and `-p <path>` |
| `chpp aot <file.chpp>` | AOT-transpile to Go and build a native binary; supports `-o`, `--emit-go`, `--target`, `--no-download` |
| `chpp cbe <file.chpp>` | Compile a native binary with the C backend; supports `-o`, `--emit-c`, `--emit-c-only`, `--cc`, `--target` |
| `chpp serve [dir] [-p port]` | Serve a directory over HTTP |
| `chpp upgrade [--check]` | Check for or install the latest release |
| `chpp version` | Print the version |
| `chpp help` | Show help |

Engineering and development commands include `chpp test`, `lint`, `fmt`, `doc`, `bench`, `check-upgrade`, `pack-standalone`, `unpack`, `impact`, `record`, `replay`, `run --profile`, `migrate --check`, `deps --health`, `explain`, `diff`, `watch`, and `stats`.

| Environment variable | Purpose |
|---|---|
| `CHPP_LANG=zh` | Switch the `chpp` interface to Chinese (English by default; `en` selects English explicitly) |
| `CHPP_GO` | `go` executable used by `chpp aot` |
| `CHPP_TOOLCHAINS_DIR` | Override the managed toolchain cache directory |
| `CHPP_CC` | C compiler used by `chpp cbe` |
| `CHMM_REPO` | Override the `chmm` package repository (`owner/repo`) |
| `CHMM_PACKAGES_DIR` | Override the `chmm` install directory |

## Documentation

- [Online documentation](https://polear234.github.io/doc/): quick start, language guide, packages, AOT, CBE, and CLI
- [docs/README.md](docs/README.md): technical documentation index
- [docs/AOT.md](docs/AOT.md) and [docs/AOT_PARITY.md](docs/AOT_PARITY.md): AOT usage and interpreter parity checklist
- [docs/BACKEND.md](docs/BACKEND.md): self-developed C backend support and limitations
- [docs/NATIVE_UI.md](docs/NATIVE_UI.md): cross-platform native window / WebView library and `window` module
- [docs/MODULES.md](docs/MODULES.md): module system, `chmm`, and the `.chm` package format
- [docs/TOOLING.md](docs/TOOLING.md) and [docs/DEVTOOLS.md](docs/DEVTOOLS.md): tooling, editors, and development environment
- [CHANGELOG.md](CHANGELOG.md) and [BENCHMARK.md](BENCHMARK.md): release history and benchmarks
- [examples/](examples/) for sample scripts; [Releases](https://github.com/polear234/chronospp/releases) and the [download page](https://polear234.github.io/chronospp/)
- [chronospp-studio](https://github.com/polear234/chronospp-studio): desktop editor and Android IDE source
- [chronospp-model-manager](https://github.com/polear234/chronospp-model-manager): standalone `chmm` package manager
- [chronospp-packages](https://github.com/polear234/chronospp-packages): official package repository

## License

[MIT](LICENSE) — you can use, modify, and redistribute Chronospp, including commercially, as long as the copyright and permission notice are included.

---

<p align="center">
  Built by <a href="https://github.com/polear234">@polear234</a> and the Chronos Contributors
</p>
