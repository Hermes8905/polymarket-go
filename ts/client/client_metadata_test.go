package client

import (
	"strings"
	"testing"
)

func TestClientMetadata(t *testing.T) {
	// Source: packages/client/src/client-metadata.test.ts:25-95.
	meta := CreateClientMetadata()
	wantPrefix := "@polymarket/client@0.24.0:go@"
	if !strings.HasPrefix(meta, wantPrefix) {
		t.Fatalf("CreateClientMetadata() = %q, want prefix %q", meta, wantPrefix)
	}

	if got := SanitizeRuntimeVersion("24.0.0\r\nSECRET"); got != "unknown" {
		t.Fatalf("SanitizeRuntimeVersion(CRLF) = %q, want unknown", got)
	}
	if got := SanitizeRuntimeVersion("1.26.8"); got != "1.26.8" {
		t.Fatalf("SanitizeRuntimeVersion(1.26.8) = %q, want 1.26.8", got)
	}

	uaCases := []struct {
		ua   string
		want string
	}{
		{"Mozilla/5.0 Chrome/140.0.0.0 Safari/537.36 Edg/140.0.3485.54", "edge@140.0.3485.54"},
		{"Mozilla/5.0 Chrome/140.0.0.0 Safari/537.36 EdgA/140.0.3485.54", "edge@140.0.3485.54"},
		{"Mozilla/5.0 Version/18.6 Safari/605.1.15 EdgiOS/140.0.3485.54", "edge@140.0.3485.54"},
		{"Mozilla/5.0 Chrome/140.0.0.0 Safari/537.36", "chrome@140.0.0.0"},
		{"Mozilla/5.0 Chromium/140.0.0.0 Safari/537.36", "chrome@140.0.0.0"},
		{"Mozilla/5.0 HeadlessChrome/140.0.0.0 Safari/537.36", "chrome@140.0.0.0"},
		{"Mozilla/5.0 CriOS/140.0.7339.39 Mobile/15E148 Safari/604.1", "chrome@140.0.7339.39"},
		{"Mozilla/5.0 Gecko/20100101 Firefox/143.0", "firefox@143.0"},
		{"Mozilla/5.0 FxiOS/143.0 Mobile/15E148 Safari/605.1.15", "firefox@143.0"},
		{"Mozilla/5.0 Version/18.6 Safari/605.1.15", "safari@18.6"},
		{"Mozilla/5.0 Safari/605.1.15", "safari@unknown"},
		{"Unrecognized browser", "browser@unknown"},
	}
	for _, tc := range uaCases {
		if got := DetectRuntimeFromUserAgent(tc.ua); got != tc.want {
			t.Errorf("DetectRuntimeFromUserAgent(%q) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}
