// Package buildinfo holds facts about the running binary, set at build time.
package buildinfo

// Version is the build's version (the git SHA in CI), set with
// -ldflags "-X soussabet/backend/internal/buildinfo.Version=<sha>".
var Version = "dev"
