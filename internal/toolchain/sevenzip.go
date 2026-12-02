package toolchain

import (
	"os/exec"
	"strings"
)

// SevenZipBinaryNames is the platform-agnostic 7-Zip search order. The
// p7zip/7-Zip CLI name comes first, then the reduced `7za` build and the
// Windows executable. Trying every name on every platform is harmless: a name
// that does not exist is simply not found, and one flat list means the archive
// tools, the capability panel and the installer guidance can never disagree
// about what "7-Zip installed" means.
//
// FileForge never downloads or bundles 7-Zip. It is an optional host binary
// like Ghostscript: the native ZIP/TAR/TAR.GZ paths work without it, and the
// engine only unlocks 7z, RAR, AES-256 ZIP and `7z t` integrity checks.
var SevenZipBinaryNames = []string{"7z", "7zz", "7za", "7z.exe"}

// SevenZipBinary is a resolved 7-Zip executable. Name is the candidate that
// matched (for diagnostics) and Path is what the lookup returned (for
// execution).
type SevenZipBinary struct {
	Name string
	Path string
}

// ResolveSevenZip returns the first candidate in SevenZipBinaryNames that
// lookPath finds. A nil lookPath uses exec.LookPath. The bool is false when no
// supported name exists.
func ResolveSevenZip(lookPath LookPathFunc) (SevenZipBinary, bool) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	for _, name := range SevenZipBinaryNames {
		path, err := lookPath(name)
		if err == nil && strings.TrimSpace(path) != "" {
			return SevenZipBinary{Name: name, Path: path}, true
		}
	}

	return SevenZipBinary{}, false
}
