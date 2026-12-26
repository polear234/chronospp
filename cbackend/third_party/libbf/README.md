# libbf (vendored)

These files are vendored from the QuickJS project's Tiny arbitrary precision
floating point library by Fabrice Bellard.

- Upstream mirror used for this copy: https://github.com/quickjs-zh/QuickJS
- Commit: `f521e7f4a7c7a5414e392aeada61954dbafa2d29`
- Files: `libbf.c`, `libbf.h`, `cutils.c`, `cutils.h`
- License: MIT (see `LICENSE` and the copyright header in each file)

The C backend embeds these files into generated builds (with `chpp_` prefixed
file names and include paths) and compiles them with `-DCONFIG_BIGNUM`. They
provide the 256-bit binary floating point arithmetic used for Chronospp
`big float` values. `big int` uses the runtime's own decimal arbitrary
precision integer implementation.
