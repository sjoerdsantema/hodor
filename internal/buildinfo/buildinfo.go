// Package buildinfo holds version metadata injected at build time via
// -ldflags "-X github.com/sjoerdsantema/lieuwe/internal/buildinfo.Version=...".
package buildinfo

var (
	// Version is the release version, e.g. 1.2.3.
	Version = "dev"
	// Commit is the git commit the binary was built from.
	Commit = "none"
	// Date is the build date.
	Date = "unknown"
)
