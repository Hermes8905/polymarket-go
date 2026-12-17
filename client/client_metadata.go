// 翻译自 packages/client/src/client-metadata.ts
package client

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

// ClientPackageVersion matches @polymarket/client package.json version (0.24.0).
const ClientPackageVersion = "0.24.0"

var (
	runtimeVersionRegex = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,63}$`)
	edgeUARegex         = regexp.MustCompile(`\bEdg(?:e|A|iOS)?(?:/([\d.]+))?`)
	chromeUARegex       = regexp.MustCompile(`\b(?:HeadlessChrome|Chrome|Chromium|CriOS)(?:/([\d.]+))?`)
	firefoxUARegex      = regexp.MustCompile(`\b(?:Firefox|FxiOS)(?:/([\d.]+))?`)
	safariTokenRegex    = regexp.MustCompile(`\bSafari/`)
	safariVersionRegex  = regexp.MustCompile(`\bVersion/([\d.]+)`)
)

// CreateClientMetadata returns package/runtime diagnostics sampled once when constructing a client.
func CreateClientMetadata() string {
	ver := strings.TrimPrefix(runtime.Version(), "go")
	return FormatClientMetadata("go", ver)
}

// FormatClientMetadata formats `@polymarket/client@<version>:<runtime>@<sanitizedVersion>`.
func FormatClientMetadata(runtimeName, version string) string {
	if runtimeName == "" {
		runtimeName = "unknown"
	}
	return fmt.Sprintf("@polymarket/client@%s:%s@%s", ClientPackageVersion, runtimeName, SanitizeRuntimeVersion(version))
}

// SanitizeRuntimeVersion validates a runtime version token or returns "unknown".
func SanitizeRuntimeVersion(version string) string {
	if runtimeVersionRegex.MatchString(version) {
		return version
	}
	return "unknown"
}

// DetectRuntimeFromUserAgent implements the user-agent runtime parsing logic from client-metadata.ts.
func DetectRuntimeFromUserAgent(userAgent string) string {
	browsers := []struct {
		name    string
		pattern *regexp.Regexp
	}{
		{name: "edge", pattern: edgeUARegex},
		{name: "chrome", pattern: chromeUARegex},
		{name: "firefox", pattern: firefoxUARegex},
	}
	for _, b := range browsers {
		if match := b.pattern.FindStringSubmatch(userAgent); match != nil {
			ver := ""
			if len(match) > 1 {
				ver = match[1]
			}
			return fmt.Sprintf("%s@%s", b.name, SanitizeRuntimeVersion(ver))
		}
	}
	if safariTokenRegex.MatchString(userAgent) {
		ver := ""
		if match := safariVersionRegex.FindStringSubmatch(userAgent); len(match) > 1 {
			ver = match[1]
		}
		return fmt.Sprintf("safari@%s", SanitizeRuntimeVersion(ver))
	}
	return "browser@unknown"
}
