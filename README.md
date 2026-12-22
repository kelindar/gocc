<p align="center">
<img width="250" height="110" src=".github/logo.png" border="0" alt="kelindar/gocc">
<br>
<img src="https://img.shields.io/github/go-mod/go-version/kelindar/gocc" alt="Go Version">
<a href="https://opensource.org/license/apache-2-0/"><img src="https://img.shields.io/badge/License-Apache-blue.svg" alt="License"></a>
</p>

# Compile C to Go assembly

gocc turns a C function into Go assembly and a matching Go declaration.
For a tight loop, you can let Clang vectorize ordinary C or write the loop
with SIMD intrinsics.

Check the generated `.go` and `.s` files into your package. Anyone building
it can use the Go toolchain alone, without Clang or cgo.

## Getting started

You'll need Go 1.27 or later, Clang and `llvm-objdump` or `objdump`.
On Ubuntu, run `sudo apt install build-essential clang llvm`. On macOS,
install the Xcode command line tools with `xcode-select --install`.

```sh
go install github.com/kelindar/gocc/cmd/gocc@latest
```

Suppose you want to sum the bytes in a Go slice. Save this as
`csrc/sum.c` under your Go package directory. Go ignores the C file there.

```c
#include <stdint.h>

// gocc: Sum(data []byte) uint64
// gocc-omit-cap: data
uint64_t sum(const uint8_t *data, uint64_t len) {
    uint64_t total = 0;
    for (uint64_t i = 0; i < len; i++) {
        total += data[i];
    }
    return total;
}
```

Run gocc from the package directory, replacing `stats` with your package name.

```sh
gocc csrc/sum.c -p stats -a amd64 -O3
```

This writes `sum.go` and `sum.s` in the current directory. You can now call
`Sum` from Go.

```go
total := Sum([]byte{10, 20, 30}) // 60
```

The `gocc:` comment gives the function its Go name and signature.
The second comment tells gocc to pass only the slice pointer and length.
The loop never needs the capacity.

## Function signatures

gocc checks each Go signature against the C function below it.
If a file contains any `gocc:` annotations, gocc generates Go declarations
only for those functions. If you leave them out entirely, gocc infers
declarations for non-static C functions that return `void`.

| Go parameter | What the C function takes |
| --- | --- |
| `string` | Pointer and length |
| `[]T` | Pointer, length and capacity |
| `[]T` listed in `gocc-omit-cap` | Pointer and length |

List slice names separated by commas, as in `// gocc-omit-cap: a, b`.
This can make room for more arguments. On amd64, three slices fit in
the six integer registers if you omit their capacities. Otherwise only
two fit. The Go signature stays the same.

### Accepting both strings and byte slices

To sum the bytes of a string without converting it to a slice, replace
the two comments above `sum` with these lines.

```c
// gocc: Sum(data []byte) uint64
// gocc-variant: SumString(data string) uint64
```

Run gocc again. Now `SumString("abc")` returns `294`. The string wrapper pads the
argument to the size of a slice and jumps to the same assembly as `Sum`.

You can add several variants. Only the function name and the choice of
`string` or `[]byte` may change. For a function with multiple such parameters,
include one signature that uses `[]byte` everywhere the variants allow it.
With variants, the C function takes a pointer and length for every string
and slice. Leave out all capacities.

## Target architectures

Use `-a` to choose a target. The default is `amd64`.

| Go architecture | Targets |
| --- | --- |
| amd64 | `amd64`, `avx2`, `avx512` |
| arm64 | `arm64`, `sve`, `sve2`, `neon` (outside Darwin), `apple` (Darwin only) |

To ship the same function on amd64 and arm64, give each pair of files
a different suffix. Run these two commands in place of the one above.

```sh
gocc csrc/sum.c -p stats -a amd64 -O3 --suffix _amd64
gocc csrc/sum.c -p stats -a arm64 -O3 --suffix _arm64
```

Cross-compilation may require headers and tools for the target. For
Linux arm64 on Ubuntu, install `gcc-aarch64-linux-gnu` and
`binutils-aarch64-linux-gnu`.

If you generate several versions for the same architecture, use
`--function-suffix` to give them distinct Go names. Check CPU support
before calling a version that requires extra instructions. For example,
`-a avx2` enables both AVX2 and FMA.

See [example/gen.sh](example/gen.sh) for the commands that build the
[matrix multiplication and auto-vectorization examples](example/).

## Reading the assembly

gocc writes Plan 9 mnemonics when the Go assembler can reproduce Clang's
machine code. Where it can't, you'll see raw bytes with the decoded
instruction in a comment. gocc formats the output with `asmfmt`.

## Limitations

Keep functions self-contained and test the generated code on each target.
gocc supports C only. It can't call external libraries or allocate heap memory.

- **Arguments.** Integer and pointer arguments share six registers on amd64
  and eight on arm64. Both targets have eight separate floating-point
  argument registers. Count the C parameters after expanding strings and slices.
- **Helper functions.** If Clang leaves a call or tail call to an internal
  helper, try `--with-internal-functions` (experimental). Helpers can't
  recurse, take arguments on the stack or serve multiple exported functions.
- **Local arrays.** Variable-length arrays and `alloca` aren't supported.
  On arm64, local variables get at most 16-byte alignment.
- **Lookup tables.** Put `static const` tables at file scope on amd64.
  Clang's Intel-syntax assembler can't reassemble the dotted names it
  generates for function-local tables. On arm64 either scope works.

### Stack alignment on amd64

Go guarantees 8-byte stack alignment on amd64. gocc rewrites aligned vector
moves on the stack to use unaligned moves. Some functions still need to
realign the stack pointer, for example when a legacy SSE instruction reads
a stack operand or a helper requires an aligned pointer to a local variable.

Go marks these functions as `SPWRITE`. Stack traces and CPU profiles stop
at that frame. Compiling with AVX can avoid the legacy SSE case.

## Remote compilation

gocc compiles locally by default. If you keep LLVM on a separate build
machine, run the server there.

```sh
go run github.com/kelindar/gocc/cmd/webserver@latest
```

The server listens on `localhost:8080`. From your development machine,
open an SSH tunnel and leave it running.

```sh
ssh -N -L 8080:localhost:8080 build-host
```

In another terminal, run the same command with `--server`.

```sh
gocc csrc/sum.c -p stats -a amd64 -O3 --server http://localhost:8080
```

The client sends the C source and local headers included with quotes,
such as `#include "sum.h"`, and writes the output locally. The
`--with-os-tag` flag uses the client's operating system. To use the
server by default, set `GOCC_SERVER`. Pass `-l` to compile locally again.
`GET /health` reports the server's compiler.

Only give trusted users access. Compiler options let clients read and
write files as the server user. If you use `--listen :8080` to accept
network connections, set the same `GOCC_TOKEN` on the server and client
and restrict network access. The token controls who can submit code.
It doesn't limit what the compiler can do.

If you're upgrading from the old hosted service, upgrade the client and
server together and set `GOCC_SERVER`. The old WebRequest protocol is
no longer supported.

## Further reading

- [c2goasm](https://github.com/minio/c2goasm) and [asm2plan9s](https://github.com/minio/asm2plan9s) by Minio
- [gorse/goat by Gorse](https://github.com/gorse-io/gorse/tree/master/cmd/goat)
- [A Primer on Go Assembly](https://github.com/teh-cmc/go-internals/blob/master/chapter1_assembly_primer/README.md)
- [Go Function in Assembly](https://github.com/golang/go/files/447163/GoFunctionsInAssembly.pdf)
- [Stack frame layout on x86-64](http://eli.thegreenplace.net/2011/09/06/stack-frame-layout-on-x86-64)
- [Compiler Explorer (interactive)](https://go.godbolt.org/)
