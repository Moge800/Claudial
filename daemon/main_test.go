package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func useTestAddressFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "device-address")
	previous := addressFilePath
	addressFilePath = func() (string, error) { return p, nil }
	t.Cleanup(func() { addressFilePath = previous })
	return p
}

func TestAddressRoundTripWithSpaceInDeviceName(t *testing.T) {
	useTestAddressFile(t)
	want := testAddress(t)

	saveAddress("Desk Dial", want)
	got, ok := loadAddress("Desk Dial")

	if !ok || got.String() != want.String() {
		t.Fatalf("round trip failed: ok=%v got=%q want=%q", ok, got.String(), want.String())
	}
}

func TestLoadAddressRejectsDifferentDeviceName(t *testing.T) {
	useTestAddressFile(t)
	saveAddress("Desk Dial", testAddress(t))

	if _, ok := loadAddress("Other Dial"); ok {
		t.Fatal("address for a different device name was accepted")
	}
}

func TestLoadLegacyAddressWithSpaceInDeviceName(t *testing.T) {
	useTestAddressFile(t)
	want := testAddress(t)
	p, err := addressFile()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("Desk Dial "+want.String()+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	got, ok := loadAddress("Desk Dial")
	if !ok || got.String() != want.String() {
		t.Fatalf("legacy load failed: ok=%v got=%q want=%q", ok, got.String(), want.String())
	}
}

func TestIsUnknownPeerError(t *testing.T) {
	if !isUnknownPeerError(errors.New("Connect failed: no peer with address: ABC")) {
		t.Fatal("unknown peer error was not recognized")
	}
	if isUnknownPeerError(errors.New("timeout on Connect")) {
		t.Fatal("ordinary out-of-range timeout must not discard the saved address")
	}
}

func TestClearAddressRemovesSavedDevice(t *testing.T) {
	useTestAddressFile(t)
	saveAddress("Desk Dial", testAddress(t))

	if err := clearAddress(); err != nil {
		t.Fatal(err)
	}

	if _, ok := loadAddress("Desk Dial"); ok {
		t.Fatal("cleared address was still loaded")
	}
}

func TestAddressOperationsUseInjectedPath(t *testing.T) {
	production := filepath.Join(t.TempDir(), "production-device-address")
	if err := os.WriteFile(production, []byte("must stay"), 0600); err != nil {
		t.Fatal(err)
	}
	testPath := useTestAddressFile(t)

	saveAddress("Desk Dial", testAddress(t))
	if err := clearAddress(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(testPath); !os.IsNotExist(err) {
		t.Fatalf("injected address file was not removed: %v", err)
	}
	if got, err := os.ReadFile(production); err != nil || string(got) != "must stay" {
		t.Fatalf("unrelated production file changed: content=%q err=%v", got, err)
	}
}

func TestLoadAddressRejectsMissingAndInvalidFiles(t *testing.T) {
	p := useTestAddressFile(t)
	if _, ok := loadAddress("Desk Dial"); ok {
		t.Fatal("missing address file was accepted")
	}
	if err := os.WriteFile(p, []byte("not-json-or-legacy"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadAddress("Desk Dial"); ok {
		t.Fatal("invalid address file was accepted")
	}
}

func TestNextScanRetryWaitIsOSSpecific(t *testing.T) {
	if !pendingConnect {
		for _, current := range []time.Duration{0, 5 * time.Second, 40 * time.Minute, time.Hour} {
			if got := nextScanRetryWait(current); got != 5*time.Second {
				t.Errorf("non-macOS nextScanRetryWait(%s)=%s, want 5s", current, got)
			}
		}
		return
	}

	tests := []struct {
		current time.Duration
		want    time.Duration
	}{
		{0, 5 * time.Second},
		{5 * time.Second, 10 * time.Second},
		{40 * time.Minute, time.Hour},
		{time.Hour, time.Hour},
	}
	for _, tc := range tests {
		if got := nextScanRetryWait(tc.current); got != tc.want {
			t.Errorf("macOS nextScanRetryWait(%s)=%s, want %s", tc.current, got, tc.want)
		}
	}
}

func TestConnectRetryWaitRemainsFiveSeconds(t *testing.T) {
	if got := connectRetryWait(); got != 5*time.Second {
		t.Fatalf("connect retry wait=%s, want 5s", got)
	}
}

func TestForgetDeviceRequested(t *testing.T) {
	if !forgetDeviceRequested([]string{"claudial-daemon", "--forget-device"}) {
		t.Fatal("--forget-device was not recognized")
	}
	for _, args := range [][]string{
		{"claudial-daemon"},
		{"claudial-daemon", "--forget-device", "extra"},
		{"claudial-daemon", "--other"},
	} {
		if forgetDeviceRequested(args) {
			t.Fatalf("unexpected forget request for %#v", args)
		}
	}
}

func logLine(i int) string { return fmt.Sprintf("%02d%s\n", i, strings.Repeat("x", 37)) } // 40 bytes

func openTestLog(t *testing.T, path string, max int64) *rotatingFile {
	t.Helper()
	r, err := openRotatingFile(path, max)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.f.Close() })
	return r
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRotatingFileMovesOversizedLogAndKeepsOneOldFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "daemon.log")
	if err := os.WriteFile(p, []byte(strings.Repeat("o", 150)), 0600); err != nil {
		t.Fatal(err)
	}
	r := openTestLog(t, p, 100)
	for i := 1; i <= 4; i++ {
		if _, err := r.Write([]byte(logLine(i))); err != nil {
			t.Fatal(err)
		}
	}

	if got, want := readFile(t, p), logLine(3)+logLine(4); got != want {
		t.Fatalf("daemon.log = %q, want %q", got, want)
	}
	if got, want := readFile(t, p+".1"), logLine(1)+logLine(2); got != want {
		t.Fatalf("daemon.log.1 = %q, want %q", got, want)
	}
}

func TestRotatingFileKeepsAllLinesWhenRenameFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "daemon.log")
	// A non-empty directory named daemon.log.1 makes the rename fail on every OS.
	if err := os.MkdirAll(filepath.Join(p+".1", "blocker"), 0700); err != nil {
		t.Fatal(err)
	}
	r := openTestLog(t, p, 100)
	var want string
	for i := 1; i <= 6; i++ {
		want += logLine(i)
		if _, err := r.Write([]byte(logLine(i))); err != nil {
			t.Fatal(err)
		}
	}

	if got := readFile(t, p); got != want {
		t.Fatalf("daemon.log = %q, want all %d lines", got, 6)
	}
}

// usageBody is trimmed from a real /api/oauth/usage response.
const usageBody = `{
  "five_hour": {"utilization": 12.0, "utilization_precise": 11.9, "resets_at": "2026-12-16T17:40:00.713775+00:00"},
  "seven_day": {"utilization": 16.0, "utilization_precise": 15.1, "resets_at": "2026-12-22T19:00:00.713795+00:00"},
  "seven_day_opus": null,
  "extra_usage": {"is_enabled": false},
  "limits": [{"kind": "session", "percent": 12}]
}`

func TestParseUsage(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 40, 0, 0, time.UTC)
	p, err := parseUsage([]byte(usageBody), now)
	if err != nil {
		t.Fatal(err)
	}
	want := payload{S: 12, SR: 300, W: 16, WR: 9020, Ok: true}
	if *p != want {
		t.Fatalf("parseUsage = %+v, want %+v", *p, want)
	}
}

func TestParseUsageNullAndOutOfRangeWindows(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	p, err := parseUsage([]byte(`{"five_hour": null, "seven_day": {"utilization": 140, "resets_at": "2026-12-16T11:00:00Z"}}`), now)
	if err != nil {
		t.Fatal(err)
	}
	// No 5-hour window yet reads as 0%; a percentage above 100 is clamped; a past reset is 0 minutes away.
	if want := (payload{S: 0, SR: 0, W: 100, WR: 0, Ok: true}); *p != want {
		t.Fatalf("parseUsage = %+v, want %+v", *p, want)
	}
	for _, body := range []string{`{"five_hour": null, "seven_day": null}`, `{}`, `not json`} {
		if _, err := parseUsage([]byte(body), now); err == nil {
			t.Fatalf("parseUsage(%s) accepted a body without usage", body)
		}
	}
}

func TestExtractTokenReadsOnlyClaudeToken(t *testing.T) {
	// An empty Claude token must never fall back to another service's token in the same file.
	raw := `{"claudeAiOauth": {"accessToken": "", "expiresAt": 0},
	         "mcpOAuth": {"plugin:github:github|x": {"accessToken": "github-token"}}}`
	if tok, ok := extractToken([]byte(raw)); ok {
		t.Fatalf("extractToken returned %q from a file without a Claude token", tok.AccessToken)
	}

	raw = `{"claudeAiOauth": {"accessToken": "claude-token", "expiresAt": 1797000000000},
	        "mcpOAuth": {"plugin:github:github|x": {"accessToken": "github-token"}}}`
	tok, ok := extractToken([]byte(raw))
	if !ok || tok.AccessToken != "claude-token" || tok.ExpiresAt != 1797000000000 {
		t.Fatalf("extractToken = %+v, %v; want the claudeAiOauth token", tok, ok)
	}

	if tok, ok := extractToken([]byte(`{"accessToken": "bare-token"}`)); !ok || tok.AccessToken != "bare-token" {
		t.Fatalf("extractToken = %+v, %v; want the bare token object", tok, ok)
	}
	if _, ok := extractToken([]byte(`"accessToken": "x"`)); ok {
		t.Fatal("extractToken accepted text that is not a JSON object")
	}
}

func TestDecodeKeychainPlainAndHex(t *testing.T) {
	const j = `{"claudeAiOauth":{"accessToken":"tok","expiresAt":1}}`
	for _, out := range []string{j + "\n", fmt.Sprintf("%x\n", j)} {
		if tok, ok := extractToken(decodeKeychain([]byte(out))); !ok || tok.AccessToken != "tok" {
			t.Fatalf("decodeKeychain(%q) gave %+v, %v", out, tok, ok)
		}
	}
}

func TestOAuthTokenExpired(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		expiresAt time.Time
		zero      bool
		want      bool
	}{
		{expiresAt: now.Add(time.Hour), want: false},
		{expiresAt: now.Add(30 * time.Second), want: true}, // within the minute of slack
		{expiresAt: now.Add(-time.Hour), want: true},
		{zero: true, want: false}, // unknown expiry: try it
	} {
		tok := oauthToken{AccessToken: "x"}
		if !tc.zero {
			tok.ExpiresAt = tc.expiresAt.UnixMilli()
		}
		if got := tok.expired(now); got != tc.want {
			t.Fatalf("expired(%+v) = %v, want %v", tok, got, tc.want)
		}
	}
}

func TestPollIntervalDefaultAndFloor(t *testing.T) {
	t.Setenv("CLAUDIAL_POLL_INTERVAL", "")
	if got := loadConfig().pollInterval; got != 15*time.Minute {
		t.Fatalf("default poll interval = %s, want 15m", got)
	}
	// The old template wrote 60; it must not hammer the endpoint.
	t.Setenv("CLAUDIAL_POLL_INTERVAL", "60")
	if got := loadConfig().pollInterval; got != 5*time.Minute {
		t.Fatalf("poll interval from 60 = %s, want the 5m floor", got)
	}
	t.Setenv("CLAUDIAL_POLL_INTERVAL", "1800")
	if got := loadConfig().pollInterval; got != 30*time.Minute {
		t.Fatalf("poll interval from 1800 = %s, want 30m", got)
	}
}

func TestTokenRenewed(t *testing.T) {
	load := func(token string, err error) func() (string, error) {
		return func() (string, error) { return token, err }
	}
	tests := []struct {
		name    string
		refused string
		load    func() (string, error)
		want    bool
	}{
		{"nothing refused", "", load("new", nil), false},
		{"still the refused token", "old", load("old", nil), false},
		{"renewed", "old", load("new", nil), true},
		{"no usable token", "old", load("", errTokenExpired), false},
	}
	for _, tt := range tests {
		if got := tokenRenewed(tt.refused, tt.load); got != tt.want {
			t.Errorf("%s: tokenRenewed() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
