package agents

import "strings"

// version is injected by release builds with:
//
//	go build -ldflags "-X main.version=<version>"
var version = "dev"

// gitCommit is injected by release builds (-X main.gitCommit=<short sha>) so a
// shipped binary is traceable to its source commit.
var gitCommit = ""

func cliVersion() string {
	v := strings.TrimSpace(version)
	if v == "" {
		return "dev"
	}
	return v
}

// cliVersionFull returns the version with the build commit appended when known,
// e.g. "1.3.18 (a1b2c3d4e5f6)".
func cliVersionFull() string {
	v := cliVersion()
	if c := strings.TrimSpace(gitCommit); c != "" {
		return v + " (" + c + ")"
	}
	return v
}
