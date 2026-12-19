# Claudial

**[日本語版 README はこちら](README_jp.md)**

A **Claude Code usage monitor** running on M5Stack Dial (ESP32-S3).

Just place it on your desk. Your session and weekly usage stay on display, refreshed every 15 minutes — a double beep warns you as you approach your limit, and a continuous alert fires when you reach it. Rotate the dial to adjust the threshold on the fly.

<table role="presentation"><tr>
<td><img src="assets/device.jpg" width="180" alt="Claudial on desk"></td>
<td><img src="assets/alert_demo.gif" width="180" alt="Alert demo (red flash + beep)"></td>
</tr></table>

---

## Stand

A 3D-printed stand keeps the dial upright with the USB port at the bottom.

> 🖨️ Stand design: [MakerWorld: M5Stack Dial Rotary Knob Stand](https://makerworld.com/ja/models/763395-m5stack-dial-rotary-knob-stand) by [DaNi 3D Lab](https://makerworld.com/en/@DaNi3DLab) — thanks!

With the stand, long-press the touch to toggle orientation — the default is "USB at bottom".

---

## Hardware

| Item | Details |
|------|---------|
| [M5Stack Dial v1.1](https://docs.m5stack.com/en/core/M5Dial) | 1.28" Round IPS LCD 240×240, rotary encoder + touch, ESP32-S3 built-in, BLE 5.0 |

---

## Repository Structure

```
Claudial/
├── firmware/   PlatformIO project (M5Stack Dial firmware)
└── daemon/     PC-side daemon (Go, Windows / macOS / Linux)
```

---

## Requirements

| Item | Requirement |
|------|------------|
| [Python 3](https://www.python.org/) | Firmware flashing via `flash.bat` / `flash.sh` (not required if using PlatformIO) |
| [PlatformIO](https://platformio.org/) | Firmware build & flash (not required if using pre-built firmware) |
| [Go 1.26+](https://go.dev/dl/) | Daemon build (not required if using pre-built binary) |
| [Claude Code](https://claude.ai/code) | Auth credentials (`claude login`) |
| Bluetooth LE 5.0 adapter | PC-side BLE communication |

---

## Setup

### Firmware

#### Option A — Flash pre-built binary — Windows / Linux (no PlatformIO required)

**Windows**

1. Download **both** `claudial-firmware.bin` and `flash.bat` from the [latest release](https://github.com/Moge800/Claudial/releases/latest) into the same folder
2. Connect M5Stack Dial via USB-C
3. Run `flash.bat` — it detects the COM port automatically if only one device is found, otherwise prompts you to select or enter it manually (requires Python)

**Linux** — tested on Arch Linux; other distros should work

1. Download **both** `claudial-firmware.bin` and `flash.sh` from the [latest release](https://github.com/Moge800/Claudial/releases/latest) into the same folder
2. Connect M5Stack Dial via USB-C
3. Run `bash flash.sh` in that folder (no need to make it executable) — it auto-selects the Espressif device when several serial ports are present and checks serial permissions with distro-specific advice (requires Python; installs esptool automatically if missing)

> **macOS:** Use Option B (PlatformIO) instead.

> **Port not found?** On Windows, you may need the [CP210x USB driver](https://www.silabs.com/developers/usb-to-uart-bridge-vcp-drivers). Install it, then replug the cable.

#### Option B — Build and flash with PlatformIO

1. Install [Visual Studio Code](https://code.visualstudio.com/)
2. Open the Extensions panel (`Ctrl+Shift+X`), search for **PlatformIO IDE**, and install it
3. Restart VS Code when prompted
4. Connect M5Stack Dial to your PC with a USB-C cable
5. Open this repository folder in VS Code (`File → Open Folder`)
6. Click the **PlatformIO icon** in the left sidebar (the alien head icon)
7. Under `m5stack-stamps3 → General`, click **Upload**
8. Wait for `SUCCESS` in the terminal — this takes about a minute on first run (downloading toolchain)

After flashing, you can unplug the USB cable. Normal use is USB-C power (charger, etc.) + BLE.

### Daemon (PC side)

**Prerequisite:** Install [Claude Code](https://claude.ai/code) and run `claude login` before starting the daemon.

#### Option A — Download pre-built binary (no Go required)

**Windows:** Download `claudial-daemon.exe` from the [latest release](https://github.com/Moge800/Claudial/releases/latest), place it anywhere you like, and run it. That's it.

**macOS** (Apple silicon / Intel): Run this in Terminal, in the folder where you want to keep the daemon.

```bash
curl -L https://github.com/Moge800/Claudial/releases/latest/download/claudial-daemon-macos.tar.gz | tar xz
./claudial-daemon
```

The macOS build is not signed with an Apple developer certificate. If you download it with a browser instead, macOS blocks the first launch until you allow it in System Settings → Privacy & Security.

**Linux** (x86_64): BlueZ is required. On ARM, such as a Raspberry Pi, build the daemon yourself (Option C).

```bash
curl -L https://github.com/Moge800/Claudial/releases/latest/download/claudial-daemon-linux-x86_64.tar.gz | tar xz
./claudial-daemon
```

#### Option B — Install script

```
# Windows — double-click or run in terminal
daemon\install.bat
```

`install.bat` prompts you to either download the pre-built binary or build from source (Go required for the build option). It also handles startup registration and auth check.

```
# Linux (tested on Arch) / macOS (untested)
chmod +x daemon/install.sh
./daemon/install.sh
```

`install.sh` always builds from source, so Go is required. It also handles startup registration and auth check.

#### Option C — Build manually

```bash
cd daemon
go build -ldflags "-H=windowsgui" -o claudial-daemon.exe .   # Windows
go build -o claudial-daemon .                                  # Linux / macOS
```

> **Linux:** Verified end-to-end on Arch Linux (flash → daemon → BLE) with v0.4.0. Connecting and reconnecting were checked again on Ubuntu 22.04 with the current Bluetooth library — Linux support contributed by [@agricartel](https://github.com/agricartel) ([#24](https://github.com/Moge800/Claudial/pull/24)), thanks! Other distros should work: `install.sh` checks BlueZ, `bluetooth.service`, and group permissions for you.
> **macOS:** Verified on a MacBook Air with the manual build (daemon → BLE), including sign-in from the Keychain and reconnecting. The pre-built binary (v0.7.1) also connects to the Dial. `install.sh` has not been tested on macOS yet.

> **How usage is read**
> Every 15 minutes the daemon asks the endpoint behind Claude Code's `/usage` command for your session and weekly usage, signed in as you through Claude Code. It sends no message, so it uses no tokens and never starts a 5-hour window. The endpoint is not publicly documented and may change, and its rate limit is shared with Claude Code's own `/usage`, so the interval can't go below 5 minutes. Between readings the daemon resends the latest values to the Dial every minute.

The daemon must **stay running** while you use Claude Code.
Use the startup registration option in `install.bat` / `install.sh` to launch it automatically on boot.

> **Windows:** The daemon runs without a console window (built with `-H=windowsgui`). It appears only as a system tray icon. The installer (`install.bat`) itself opens a temporary console window, which closes when installation is complete.

**Uninstall (Windows)**

1. Right-click the tray icon → **Quit**
2. Delete `claudial-daemon.exe` and `daemon.log` from the install folder
3. Delete the startup shortcut: open `shell:startup` in Explorer and remove `Claudial.lnk`

> **Keeping the sign-in fresh**
> The daemon reads Claude Code's sign-in from `~/.claude/.credentials.json` (on macOS, from the Keychain item `Claude Code-credentials`). It expires after about 8 hours, and only Claude Code running in a terminal (`claude`) renews it; the Claude desktop app keeps its sign-in elsewhere. If the Dial shows the offline screen and the log says `No usable token`, start `claude` in a terminal once (or run `claude login`). The daemon picks up the new sign-in within a minute.

**Replacing a Dial on macOS**

macOS remembers a previously connected BLE peripheral by its CoreBluetooth UUID. If you replace the Dial and the daemon keeps waiting for the old one, quit the daemon and clear the saved UUID before restarting it:

```bash
./claudial-daemon --forget-device
```

The next normal launch will discover and save the replacement Dial. The daemon deliberately does not discard a known UUID after ordinary connection timeouts, because an out-of-range Dial is indistinguishable from a replaced one and repeated macOS scans leak memory in the current Bluetooth dependency.

On macOS, when no device has ever been saved, failed discovery attempts back off from 5 seconds to a maximum of 1 hour. Restart the daemon to trigger an immediate scan. Windows and Linux retain the 5-second rediscovery interval.

**Configuration (optional)**

Copy `daemon/.env.example` to `daemon/.env` and edit:

```env
CLAUDIAL_DEVICE_NAME=Claudial    # BLE device name (must match firmware)
CLAUDIAL_POLL_INTERVAL=900       # How often to read usage, in seconds (minimum 300)
CLAUDIAL_SCAN_TIMEOUT=15         # BLE scan timeout in seconds
CLAUDIAL_LOG_MAX_MB=5            # daemon.log size in MB before it moves to daemon.log.1 (one old file is kept)
```

> **Config changes take effect on restart.** On Windows, use Quit → relaunch (or the systray **Open Config** tooltip is a reminder of this).

---

## Usage

### Setting Warning Limits

The rotary dial is the core interaction — it lets you set the usage threshold at which Claudial warns you, directly on the device with no app or config file needed.

1. **Short-press** the touch screen to select which limit to edit — **Session** or **Week** (the active one is highlighted on the display)
2. **Rotate the dial** to raise or lower the threshold **±1% per click**
3. The limit is **saved to non-volatile storage ~1 second after you stop turning** — it persists across reboots and power cuts, no reflashing needed (avoid power-cycling immediately after adjusting)

> **Example:** Set Session limit to 80% → Claudial double-beeps when you hit 75%, then flashes red and beeps continuously at 80%.

### Controls

| Action | Behavior |
|--------|----------|
| Rotate dial | Adjust active limit ±1% |
| Touch (short) | Switch edit target: Session ↔ Week |
| Touch (during alert) | Mute alert |
| Touch (hold 1 sec) | Flip screen orientation 180° and reboot |

### Screen Orientation

The device stores the screen orientation in NVS (non-volatile storage), so it persists across reboots without reflashing.

| Orientation | When to use |
|-------------|-------------|
| USB at bottom (default) | With 3D-printed stand |
| USB at top | Cable-hanging / direct USB connection |

Long-press the touch screen for 1 second to toggle between orientations. The device beeps and reboots automatically.

---

## Alert Behavior

| Usage | Action |
|-------|--------|
| Limit − 5% | Double beep (once) |
| Limit reached | Red screen flash + continuous beeping |
| Touch | Mute until usage drops below limit |

---

## BLE Protocol

Uses claudial-specific UUIDs (RFC 4122 v4, base `29590732-a70c-4ea9-a739-…`).

| Item | UUID |
|------|------|
| Service | `29590732-a70c-4ea9-a739-000000000001` |
| RX Characteristic (write) | `29590732-a70c-4ea9-a739-000000000002` |
| TX Characteristic (notify) | `29590732-a70c-4ea9-a739-000000000003` |

JSON payload (daemon → device):

```json
{ "s": 45, "sr": 120, "w": 28, "wr": 7200, "pi": 60, "ok": true, "st": false }
```

| Field | Meaning |
|-------|---------|
| `s` | Session usage (%) |
| `sr` | Minutes until session reset |
| `w` | Weekly usage (%) |
| `wr` | Minutes until weekly reset |
| `pi` | Seconds until the next packet (60 or less) — used by the device to compute the offline timeout (`pi×2+30s`) |
| `ok` | Fetch success flag (`false` = token error; triggers immediate offline screen) |
| `st` | Stale flag — `true` when sending a cached previous value (e.g. during rate limiting); device dims the gauge colors |

---

## License

MIT — see [LICENSE](LICENSE).

Inspired by [Clawdmeter](https://github.com/HermannBjorgvin/Clawdmeter) by [@HermannBjorgvin](https://github.com/HermannBjorgvin). The way usage is read is inspired by that project; BLE UUIDs and all other implementation details are original.
