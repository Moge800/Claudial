// Claudial daemon — Claude Code usage monitor via BLE.
//
// Usage is read from the endpoint behind Claude Code's /usage with the user's
// Claude Code sign-in, as Clawdmeter (github.com/HermannBjorgvin/Clawdmeter)
// does while idle. It sends no message, so it spends no tokens and never starts
// a 5-hour window.
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"tinygo.org/x/bluetooth"
)

const (
	usageURL             = "https://api.anthropic.com/api/oauth/usage"
	rxUUID               = "29590732-a70c-4ea9-a739-000000000002"
	maxRetryWait         = time.Hour
	initialScanRetryWait = 5 * time.Second
	maxScanRetryWait     = time.Hour
	// usage エンドポイントはアカウント単位で厳しく回数制限され、その枠は Claude Code 自身の /usage と共有。
	// The usage endpoint is tightly rate-limited per account, sharing its budget with Claude Code's own /usage.
	defaultPollInterval = 15 * time.Minute
	minPollInterval     = 5 * time.Minute
	// Dial へは取得間隔とは別にこの間隔で最新値を送り直し、BLE の切断を早く検知する。
	// The latest reading is resent to the Dial this often, independent of polling, so a dropped
	// BLE link is noticed quickly.
	heartbeatInterval = time.Minute
)

// retryExpired は fetchUsage がトークンを拒否された（401/403）ときの専用センチネル値。
// retryExpired is the sentinel returned by fetchUsage when the token is refused (401/403).
// 負の Retry-After 日時と区別するため time.Duration の最小値を使う。
// Using MinInt64 distinguishes it from a legitimate negative Retry-After date.
const retryExpired = time.Duration(-1 << 63)

// errTokenExpired は保存されたトークンが期限切れのときに loadToken が返す。
// errTokenExpired is returned by loadToken when the stored token has expired.
var errTokenExpired = errors.New("token expired")

// ---- config ----

type config struct {
	deviceName   string
	pollInterval time.Duration
	scanTimeout  time.Duration
	logMaxBytes  int64
}

func loadConfig() config {
	// 実行ファイルと同じディレクトリの .env を読む（なければ無視）
	// Load .env from the executable's directory (ignored if absent).
	if exe, err := os.Executable(); err == nil {
		_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}
	// カレントディレクトリの .env も読む（開発時用）
	// Also load .env from the current directory (for development).
	_ = godotenv.Load()

	cfg := config{
		deviceName:   "Claudial",
		pollInterval: defaultPollInterval,
		scanTimeout:  15 * time.Second,
		logMaxBytes:  5 << 20,
	}
	if v := os.Getenv("CLAUDIAL_DEVICE_NAME"); v != "" {
		cfg.deviceName = v
	}
	if v := os.Getenv("CLAUDIAL_POLL_INTERVAL"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			// 旧既定値 60 の .env が残っていても、Claude Code と共有の回数制限を食い潰さない。
			// Keeps an old .env with the former default of 60 from draining the limit shared with Claude Code.
			cfg.pollInterval = max(time.Duration(n)*time.Second, minPollInterval)
		}
	}
	if v := os.Getenv("CLAUDIAL_SCAN_TIMEOUT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.scanTimeout = time.Duration(n) * time.Second
		}
	}
	if v := os.Getenv("CLAUDIAL_LOG_MAX_MB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.logMaxBytes = int64(n) << 20
		}
	}
	return cfg
}

// ---- credentials ----

func loadToken() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	candidates := []string{
		filepath.Join(home, ".claude", ".credentials.json"),
	}
	// Windows 固有のフォールバックパス（環境変数が未設定の環境では追加しない）
	// Windows-specific fallback paths (skipped when the env var is unset).
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Claude", ".credentials.json"))
	}
	if v := os.Getenv("APPDATA"); v != "" {
		candidates = append(candidates, filepath.Join(v, "Claude", ".credentials.json"))
	}
	var raws [][]byte
	// macOS の Claude Code はログイン情報をファイルでなく Keychain に置くので、先にそちらを読む。
	// On macOS, Claude Code keeps its sign-in in the Keychain rather than the file, so read that first.
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", "Claude Code-credentials", "-w").Output(); err == nil {
			raws = append(raws, decodeKeychain(out))
		}
	}
	for _, p := range candidates {
		if raw, err := os.ReadFile(p); err == nil {
			raws = append(raws, raw)
		}
	}
	expired := false
	for _, raw := range raws {
		tok, ok := extractToken(raw)
		if !ok {
			continue
		}
		// 期限切れのトークンで呼ぶと 401 が続き、やがて 429 に変わるので使わない。
		// An expired token only earns 401s, which turn into 429s, so it is not used.
		if tok.expired(time.Now()) {
			expired = true
			continue
		}
		return tok.AccessToken, nil
	}
	if expired {
		return "", errTokenExpired
	}
	return "", fmt.Errorf("accessToken not found in credentials")
}

// decodeKeychain は security -w の出力を JSON に戻す。中身によっては16進で出てくるため。
// decodeKeychain turns `security -w` output back into JSON; depending on the contents it comes out as hex.
func decodeKeychain(out []byte) []byte {
	s := strings.TrimSpace(string(out))
	if b, err := hex.DecodeString(s); err == nil {
		return b
	}
	return []byte(s)
}

// oauthToken は Claude Code の認証情報のうち daemon が使う部分。
// oauthToken is the part of Claude Code's credentials the daemon uses.
type oauthToken struct {
	AccessToken string `json:"accessToken"`
	ExpiresAt   int64  `json:"expiresAt"` // UNIX ミリ秒、0 は不明 / unix milliseconds, 0 if unknown
}

// expired は、期限が分かっていて1分以内に切れるとき true。
// expired reports whether the token is known to expire within a minute of now.
func (t oauthToken) expired(now time.Time) bool {
	return t.ExpiresAt > 0 && time.UnixMilli(t.ExpiresAt).Before(now.Add(time.Minute))
}

// extractToken は Claude 自身のトークンだけを読む。同じファイルに MCP サーバー用のトークン（mcpOAuth）も
// 入るため、claudeAiOauth（またはトークンだけの旧形式）以外は読まない。
// extractToken reads only Claude's own token. The same file holds MCP servers' tokens (mcpOAuth),
// which must never be sent to Anthropic, so nothing but claudeAiOauth (or a bare token object) is read.
func extractToken(raw []byte) (oauthToken, bool) {
	var file struct {
		oauthToken
		ClaudeAiOauth *oauthToken `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return oauthToken{}, false
	}
	tok := file.oauthToken
	if file.ClaudeAiOauth != nil {
		tok = *file.ClaudeAiOauth
	}
	return tok, tok.AccessToken != ""
}

// ---- API ----

type payload struct {
	S  int  `json:"s"`
	SR int  `json:"sr"`
	W  int  `json:"w"`
	WR int  `json:"wr"`
	PI int  `json:"pi"` // 次の送信までの秒数 — M5側のタイムアウト算出用 / seconds until the next packet — used by M5 to derive its timeout
	Ok bool `json:"ok"` // 取得成功フラグ / fetch success flag
	St bool `json:"st"` // 値が古い（cachedフォールバック）/ value is stale (cached fallback)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// tokenRenewed は、エンドポイントに拒否されたトークンが新しいものに替わっていれば true。
// tokenRenewed reports whether the token the endpoint refused has been replaced by a new one.
func tokenRenewed(refused string, load func() (string, error)) bool {
	if refused == "" {
		return false
	}
	token, err := load()
	return err == nil && token != refused
}

func fetchUsage(ctx context.Context, token string, cfg config) (p *payload, retryAfter time.Duration) {
	req, err := http.NewRequestWithContext(ctx, "GET", usageURL, nil)
	if err != nil {
		log.Printf("request build error: %v", err)
		return nil, 0
	}
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "claudial-daemon")
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		// コンテキストキャンセル（Quit）は正常終了 — エラーログを出さない。
		// Context cancellation (Quit) is a clean exit — don't log as an error.
		if ctx.Err() != nil {
			return nil, 0
		}
		log.Printf("API error: %v", err)
		return nil, 0
	}
	defer func() {
		io.Copy(io.Discard, resp.Body) // keep-alive のためボディを読み切る / drain body to keep the connection alive
		resp.Body.Close()
	}()

	if resp.StatusCode == 429 {
		wait := cfg.pollInterval
		if ra := resp.Header.Get("retry-after"); ra != "" {
			// Retry-After は秒数またはHTTP-date形式 / Retry-After can be delta-seconds or HTTP-date.
			if secs, err := strconv.ParseFloat(ra, 64); err == nil {
				wait = time.Duration(secs) * time.Second
			} else if t, err := http.ParseTime(ra); err == nil {
				// 過去日時は負値になるので0にclamp（401センチネルと混同しないため）
				// Clamp past dates to 0 to avoid confusion with the 401 sentinel.
				if d := time.Until(t); d > 0 {
					wait = d
				}
			}
		}
		if wait > maxRetryWait {
			wait = maxRetryWait
		}
		log.Printf("Rate limited. Retry after %.0fs", wait.Seconds())
		return nil, wait
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		log.Printf("Usage endpoint HTTP %d: token refused — start Claude Code in a terminal to refresh it", resp.StatusCode)
		return nil, retryExpired // 専用センチネルで拒否を通知 / dedicated sentinel for a refused token
	}
	if resp.StatusCode >= 400 {
		log.Printf("Usage endpoint HTTP %d", resp.StatusCode)
		return nil, 0
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		log.Printf("Usage response read error: %v — falling back to cache", err)
		return nil, 0
	}
	p, err = parseUsage(body, time.Now())
	if err != nil {
		log.Printf("Usage response unreadable: %v — falling back to cache", err)
		return nil, 0
	}
	return p, 0
}

// usageWindow は /api/oauth/usage の five_hour / seven_day の1枠。
// usageWindow is one of the five_hour / seven_day windows from /api/oauth/usage.
type usageWindow struct {
	Utilization *float64 `json:"utilization"` // 0〜100
	ResetsAt    string   `json:"resets_at"`   // RFC 3339
}

// parseUsage は /api/oauth/usage の本文を payload にする。null の枠（5時間枠が始まっていない等）は 0% として扱う。
// parseUsage turns an /api/oauth/usage body into a payload. A null window (such as a 5-hour
// window that hasn't started) reads as 0%.
func parseUsage(body []byte, now time.Time) (*payload, error) {
	var r struct {
		FiveHour *usageWindow `json:"five_hour"`
		SevenDay *usageWindow `json:"seven_day"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	if r.FiveHour == nil && r.SevenDay == nil {
		return nil, errors.New("no usage windows")
	}
	pct := func(w *usageWindow) int {
		if w == nil || w.Utilization == nil {
			return 0
		}
		return int(math.Round(math.Max(0, math.Min(100, *w.Utilization))))
	}
	resetMin := func(w *usageWindow) int {
		if w == nil {
			return 0
		}
		t, err := time.Parse(time.RFC3339, w.ResetsAt)
		if err != nil || !t.After(now) {
			return 0
		}
		return int(math.Round(t.Sub(now).Minutes()))
	}
	return &payload{
		S:  pct(r.FiveHour),
		SR: resetMin(r.FiveHour),
		W:  pct(r.SevenDay),
		WR: resetMin(r.SevenDay),
		Ok: true,
	}, nil
}

// ---- BLE ----

var adapter = bluetooth.DefaultAdapter

// pendingConnectTimeout は tinygo bluetooth の Connect が受け付ける最大待ち時間（uint16 × 0.625ms ≒ 41 秒）。
// 待ち時間が尽きたら run() のループが Connect を呼び直す。
// pendingConnectTimeout is the longest wait tinygo bluetooth's Connect accepts (uint16 × 0.625 ms ≈ 41 s).
// When it expires, the loop in run() simply calls Connect again.
const pendingConnectTimeout = bluetooth.Duration(math.MaxUint16)

// addressFilePath はテストで実ユーザーのホームディレクトリへ触れないよう差し替え可能にする。
// addressFilePath is replaceable so tests never need to touch the real user home directory.
var addressFilePath = defaultAddressFilePath

func defaultAddressFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claudial", "device-address"), nil
}

// addressFile は最後に接続したデバイスのアドレスを保存するファイル（~/.claudial/device-address）。
// 内容はデバイス名とアドレスを持つ JSON。
// addressFile stores the address of the last connected device (~/.claudial/device-address).
// It contains JSON with the device name and address.
func addressFile() (string, error) {
	return addressFilePath()
}

type savedAddress struct {
	DeviceName string `json:"device_name"`
	Address    string `json:"address"`
}

func parseSavedAddress(raw []byte) (savedAddress, bool) {
	var saved savedAddress
	if err := json.Unmarshal(raw, &saved); err == nil && saved.DeviceName != "" && saved.Address != "" {
		return saved, true
	}

	// PR #25 initially used "<device name> <address>". Split from the end so
	// existing files keep working even when the configured device name has spaces.
	legacy := strings.TrimSpace(string(raw))
	separator := strings.LastIndexByte(legacy, ' ')
	if separator <= 0 || separator == len(legacy)-1 {
		return savedAddress{}, false
	}
	return savedAddress{
		DeviceName: legacy[:separator],
		Address:    legacy[separator+1:],
	}, true
}

// loadAddress は保存済みアドレスを返す。ファイルがない、または別のデバイス名なら false。
// loadAddress returns the saved address, or false if there is none or it belongs to another device name.
func loadAddress(deviceName string) (bluetooth.Address, bool) {
	var addr bluetooth.Address
	p, err := addressFile()
	if err != nil {
		return addr, false
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return addr, false
	}
	saved, ok := parseSavedAddress(raw)
	if !ok || saved.DeviceName != deviceName {
		return addr, false
	}
	addr.Set(saved.Address)
	return addr, addr.String() == saved.Address
}

func saveAddress(deviceName string, addr bluetooth.Address) {
	p, err := addressFile()
	if err == nil {
		if err = os.MkdirAll(filepath.Dir(p), 0700); err == nil {
			var data []byte
			data, err = json.Marshal(savedAddress{
				DeviceName: deviceName,
				Address:    addr.String(),
			})
			if err == nil {
				data = append(data, '\n')
				err = os.WriteFile(p, data, 0600)
			}
		}
	}
	if err != nil {
		log.Printf("Cannot save device address: %v", err)
	}
}

func clearAddress() error {
	p, err := addressFile()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func isUnknownPeerError(err error) bool {
	// tinygo bluetooth v0.15.0 exposes this condition only as an error string.
	return err != nil && strings.Contains(err.Error(), "no peer with address")
}

func nextScanRetryWait(current time.Duration) time.Duration {
	// macOS only: repeated scans leak through tinygo bluetooth/cbgo. Other
	// platforms retain the historical 5-second rediscovery interval.
	if !pendingConnect {
		return initialScanRetryWait
	}
	if current < initialScanRetryWait {
		return initialScanRetryWait
	}
	if current >= maxScanRetryWait/2 {
		return maxScanRetryWait
	}
	return current * 2
}

func connectRetryWait() time.Duration {
	return initialScanRetryWait
}

func findDevice(ctx context.Context, cfg config) (bluetooth.ScanResult, error) {
	log.Printf("Scanning for '%s'...", cfg.deviceName)

	found := make(chan bluetooth.ScanResult, 1)
	scanErr := make(chan error, 1)

	// adapter.Scan() はブロッキング呼び出しのため goroutine で実行する。
	// adapter.Scan() blocks until StopScan() is called, so run it in a goroutine.
	go func() {
		err := adapter.Scan(func(a *bluetooth.Adapter, r bluetooth.ScanResult) {
			if r.LocalName() == cfg.deviceName {
				a.StopScan()
				// non-blocking: 複数回検出されても最初の1件だけ確定 / keep only the first hit
				select {
				case found <- r:
				default:
				}
			}
		})
		if err != nil {
			scanErr <- err
		}
	}()

	// タイムアウト・キャンセル側から StopScan() を呼ぶことで goroutine を解放する。
	// Call StopScan() from the timeout/cancel arm to unblock the scan goroutine.
	select {
	case r := <-found:
		log.Printf("Found: %s", r.Address)
		return r, nil
	case err := <-scanErr:
		return bluetooth.ScanResult{}, err
	case <-time.After(cfg.scanTimeout):
		adapter.StopScan()
		// タイムアウト直前にコールバックが結果を詰めていた場合を救う / Drain any result queued just before timeout.
		select {
		case r := <-found:
			log.Printf("Found (at timeout boundary): %s", r.Address)
			return r, nil
		default:
		}
		return bluetooth.ScanResult{}, fmt.Errorf("device '%s' not found", cfg.deviceName)
	case <-ctx.Done():
		adapter.StopScan()
		// キャンセル時はfoundを捨てる — 拾うとConnect（キャンセル不能）へ進んでしまう。
		// On cancel, discard any queued result — returning it would enter Connect, which ignores ctx.
		return bluetooth.ScanResult{}, ctx.Err()
	}
}

func run(ctx context.Context, cfg config) error {
	log.Printf("Config: device=%s poll=%s scan_timeout=%s log_max=%dMB",
		cfg.deviceName, cfg.pollInterval, cfg.scanTimeout, cfg.logMaxBytes>>20)

	// adapter.Enable() は呼び出し側が一度だけ行う。run() は再開ループから
	// 複数回呼ばれうるため、ここで Enable すると Windows で再有効化エラーになる。
	// The caller enables the adapter once — run() may be called repeatedly by the
	// restart loop, and re-Enable would error on Windows.

	var cached *payload // セッションをまたいで Dial に見せる値を保持 / what the Dial should show, kept across sessions
	// 再接続のたびに取得し直すと回数制限を食うので、次の取得時刻も接続をまたいで保持する。
	// Refetching on every reconnect would drain the rate limit, so the next fetch time survives reconnects too.
	var nextFetch time.Time
	var refused string // エンドポイントに拒否されたトークン / the token the endpoint refused, if any
	knownAddr, haveKnown := loadAddress(cfg.deviceName)
	waiting := false // 接続待ちログを一度だけ出すためのフラグ / log the waiting state only once
	scanRetryWait := time.Duration(0)
	for {
		// キャンセル済みなら終了 / Exit if context was cancelled (e.g. tray Quit).
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		var dev bluetooth.Device
		if pendingConnect && haveKnown {
			// 既知デバイスはスキャンせず、圏内に入るまで接続要求を保留して待つ（reconnect_darwin.go 参照）。
			// Known device: don't scan, keep a connect request pending until it is in range (see reconnect_darwin.go).
			var err error
			dev, err = adapter.Connect(knownAddr, bluetooth.ConnectionParams{ConnectionTimeout: pendingConnectTimeout})
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				if isUnknownPeerError(err) {
					log.Printf("Saved device %s is no longer known. Clearing it and scanning again...", knownAddr)
					if clearErr := clearAddress(); clearErr != nil {
						log.Printf("Cannot clear saved device address: %v", clearErr)
					}
					haveKnown = false
					waiting = false
					scanRetryWait = 0
					continue
				}
				if !waiting {
					log.Printf("Device %s not in range (%v). Waiting for it without scanning...", knownAddr, err)
					waiting = true
				}
				select {
				case <-time.After(5 * time.Second):
				case <-ctx.Done():
					return nil
				}
				continue
			}
			waiting = false
		} else {
			result, err := findDevice(ctx, cfg)
			if err != nil {
				if ctx.Err() != nil {
					return nil // キャンセルによる終了は正常 / clean exit on cancel
				}
				scanRetryWait = nextScanRetryWait(scanRetryWait)
				log.Printf("Scan error: %v. Retrying in %s...", err, scanRetryWait)
				select {
				case <-time.After(scanRetryWait):
				case <-ctx.Done():
					return nil
				}
				continue
			}
			// Discovery succeeded, so any accumulated scan-failure backoff no
			// longer applies. A subsequent connection failure retries after the
			// normal fixed interval on every platform.
			scanRetryWait = 0

			// findDevice成功後でもキャンセル済みならConnectをスキップする。
			// Connect は ctx 非対応のため、ここでガードしないとQuitが長引く。
			// Guard against ctx cancellation that arrived after findDevice returned —
			// Connect ignores ctx, so skipping it here keeps Quit responsive.
			if ctx.Err() != nil {
				return nil
			}

			// tinygo bluetooth の Connect/DiscoverServices はコンテキスト非対応のため、
			// Quit 時はこれらの完了を待つ必要がある（通常数秒以内）。
			// Connect/DiscoverServices do not support context cancellation in tinygo bluetooth;
			// Quit will wait for them to complete (normally within a few seconds).
			dev, err = adapter.Connect(result.Address, bluetooth.ConnectionParams{})
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				retryWait := connectRetryWait()
				log.Printf("Connect error: %v. Retrying discovery in %s...", err, retryWait)
				select {
				case <-time.After(retryWait):
				case <-ctx.Done():
					return nil
				}
				continue
			}
			knownAddr, haveKnown = result.Address, true
			saveAddress(cfg.deviceName, result.Address)
		}
		scanRetryWait = 0
		log.Println("Connected!")

		if err := runSession(ctx, &dev, cfg, &cached, &nextFetch, &refused); err != nil {
			dev.Disconnect()
			if ctx.Err() != nil {
				return nil // キャンセルによるセッション終了は正常 / clean exit on cancel
			}
			log.Printf("Session error: %v", err)
		} else {
			dev.Disconnect()
		}
		log.Println("Disconnected. Reconnecting...")
	}
}

func mustUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

func runSession(ctx context.Context, dev *bluetooth.Device, cfg config, cached **payload, nextFetch *time.Time, refused *string) error {
	// Connect完了後にキャンセルが到着していた場合はDiscoverServices（非対応）の前に終了する。
	// Exit before DiscoverServices (non-cancellable) if ctx was cancelled after Connect returned.
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// WinRT では Connect 直後に discover が失敗することがある → 最大3回リトライ
	// On WinRT, discovery can fail right after Connect → retry up to 3 times.
	var svc []bluetooth.DeviceService
	for attempt := 1; attempt <= 3; attempt++ {
		select {
		case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
		// ウェイト完了後にキャンセルが来ていた場合もDiscoverServices（非対応）の前に終了する。
		// Also guard after the wait fires — DiscoverServices is non-cancellable.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var discErr error
		svc, discErr = dev.DiscoverServices([]bluetooth.UUID{
			mustUUID("29590732-a70c-4ea9-a739-000000000001"),
		})
		if discErr == nil && len(svc) > 0 {
			break
		}
		log.Printf("DiscoverServices attempt %d failed: %v", attempt, discErr)
		// status 2 = WinRT AsyncStatus::Canceled — retrying causes a CGO crash.
		// Return immediately and let the outer loop reconnect.
		if discErr != nil && strings.HasSuffix(discErr.Error(), "status 2") {
			return fmt.Errorf("discover service: canceled (status 2), reconnecting: %w", discErr)
		}
		if attempt == 3 {
			if discErr != nil {
				return fmt.Errorf("discover service: %w", discErr)
			}
			return fmt.Errorf("discover service: no matching service found")
		}
	}

	chars, err := svc[0].DiscoverCharacteristics([]bluetooth.UUID{
		mustUUID(rxUUID),
	})
	if err != nil {
		return fmt.Errorf("discover characteristic: %w", err)
	}
	if len(chars) == 0 {
		return fmt.Errorf("discover characteristic: RX characteristic not found")
	}
	rx := chars[0]

	tokenWarned := false // トークン不在のログを一度だけ出す / log a missing token only once
	for {
		// キャンセル後はBLE書き込みもエンドポイント呼び出しもしない / No BLE write or endpoint call after cancel.
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// 次の取得時刻までは、再接続直後でもエンドポイントを呼ばず、手元の値を一定間隔で送り直す。
		// Until the next fetch is due, reconnects included, the endpoint is left alone and the
		// current value is resent every heartbeat.
		// 例外は拒否されたトークンが更新されたときで、待たずに取得する。
		// The exception is a refused token that has been renewed: that is fetched with at once.
		if wait := time.Until(*nextFetch); wait > 0 && !tokenRenewed(*refused, loadToken) {
			step := min(wait, heartbeatInterval)
			if *cached != nil {
				(*cached).PI = int(math.Ceil(step.Seconds()))
				data, _ := json.Marshal(*cached)
				if _, err := rx.WriteWithoutResponse(data); err != nil {
					return fmt.Errorf("BLE write: %w", err)
				}
			}
			select {
			case <-time.After(step):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}

		token, err := loadToken()
		if err != nil {
			// トークンが無い・切れているうちは保存先だけを見直し、Claude Code が更新するのを待つ。
			// While there is no valid token, only the stored sign-in is re-read until Claude Code refreshes it.
			if !tokenWarned {
				log.Printf("No usable token (%v) — start Claude Code in a terminal to refresh it", err)
				tokenWarned = true
			}
			*cached = &payload{Ok: false}
			*nextFetch = time.Now().Add(heartbeatInterval)
			continue
		}
		tokenWarned = false

		p, retryAfter := fetchUsage(ctx, token, cfg)

		// コンテキストキャンセルはfetchUsageがnil,0を返す — BLE書き込みへ進まず即リターン。
		// If ctx was cancelled, fetchUsage returns nil,0 — exit before any BLE write.
		if ctx.Err() != nil {
			return ctx.Err()
		}

		wait := cfg.pollInterval
		if retryAfter > 0 {
			wait = retryAfter
			log.Printf("Waiting %.0fs before the next usage request...", wait.Seconds())
		}
		*nextFetch = time.Now().Add(wait)
		*refused = ""

		switch {
		case retryAfter == retryExpired:
			*refused = token
			*cached = &payload{Ok: false} // トークン拒否 → オフライン画面 / token refused → offline screen
		case p != nil:
			*cached = p
			log.Printf("Usage: session %d%% (resets in %dm), week %d%% (resets in %dm)", p.S, p.SR, p.W, p.WR)
		case *cached != nil:
			(*cached).St = true // フォールバック = 古い値 / fallback = stale value
			log.Printf("Using cached (stale): %+v", **cached)
		default:
			*cached = &payload{Ok: false}
		}
	}
}

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	if forgetDeviceRequested(os.Args) {
		if err := clearAddress(); err != nil {
			log.Fatalf("Cannot clear saved device address: %v", err)
		}
		log.Println("Saved device address cleared. Restart the daemon to discover a replacement device.")
		return
	}
	ensureSingleInstance() // 多重起動を防ぐ / Exit if another instance is already running.
	cfg := loadConfig()
	setupLogFile(cfg.logMaxBytes)
	runWithTray(cfg)
}

func forgetDeviceRequested(args []string) bool {
	return len(args) == 2 && args[1] == "--forget-device"
}

// setupLogFile はexeと同じフォルダにdaemon.logを作成しlogの出力先に追加する。
// setupLogFile creates daemon.log next to the executable and tees log output to it.
// maxBytes を超えたら daemon.log.1 に退避する（古い世代は1つだけ）。
// Past maxBytes the file is rotated to daemon.log.1, keeping a single old file.
func setupLogFile(maxBytes int64) {
	// os.Executable()失敗時はカレントディレクトリの daemon.log にフォールバック。
	// tray.logPath() と同じフォールバックパスを使うことで Open Log が常に有効になる。
	// Fall back to "daemon.log" in cwd on failure, matching tray.logPath()'s fallback.
	logFile := "daemon.log"
	if exe, err := os.Executable(); err == nil {
		logFile = filepath.Join(filepath.Dir(exe), "daemon.log")
	}
	f, err := openRotatingFile(logFile, maxBytes)
	if err != nil {
		log.Printf("Cannot open log file %s: %v", logFile, err)
		return
	}
	// ファイルを先にしてstdout失敗時もファイル書き込みを保証 / File first: ensures log is written even if stdout is invalid (windowsgui).
	log.SetOutput(io.MultiWriter(f, os.Stdout))
	log.Printf("Logging to %s", logFile)
}

// rotatingFile は log パッケージ専用の出力先。log.Logger が書き込みを直列化するのでロックは持たない。
// rotatingFile is the log package's output; log.Logger serializes writes, so it holds no lock.
type rotatingFile struct {
	path     string
	max      int64
	f        *os.File
	size     int64
	rotateAt int64 // このサイズを超える書き込みで退避する / a write past this size triggers rotation
}

func openRotatingFile(path string, max int64) (*rotatingFile, error) {
	r := &rotatingFile{path: path, max: max, rotateAt: max}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *rotatingFile) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, st.Size()
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	if r.f == nil {
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	if r.size > 0 && r.size+int64(len(p)) > r.rotateAt {
		if err := r.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

// Windows は開いたままのファイルを改名できないので、閉じてから改名する。
// 改名できなければ（他のアプリが開いている等）同じファイルに書き続け、さらに max 書いたら再挑戦する。
// Windows cannot rename an open file, so close it first. If the rename fails (another app
// holds the file), keep appending and retry after another max bytes instead of on every write.
func (r *rotatingFile) rotate() error {
	r.f.Close()
	renameErr := os.Rename(r.path, r.path+".1")
	if err := r.open(); err != nil {
		r.f = nil
		return err
	}
	if renameErr != nil {
		r.rotateAt = r.size + r.max
	} else {
		r.rotateAt = r.max
	}
	return nil
}
