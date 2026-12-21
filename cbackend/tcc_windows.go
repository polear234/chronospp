//go:build windows

package cbackend

import _ "embed"

// tcc-win64.zip is TinyCC 0.9.27 win64 (https://bellard.org/tcc/,
// LGPL-2.1+, see TCC-LICENSE.txt). Bundled so `chpp cbe` works without any
// externally installed compiler on Windows.
//
//go:embed tcc-win64.zip
var tccBundledZip []byte

const tccBundledName = "tcc-0.9.27-win64"
