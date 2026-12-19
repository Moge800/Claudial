# Claudial

**[English README is here](README.md)**

M5Stack Dial（ESP32-S3）上で動く **Claude Code 使用量モニター**。

デスクに置くだけ。セッション・週間の使用率を常時表示し（15分ごとに更新）、閾値に近づくとダブルビープ、到達すると継続的な警告音で知らせます。ダイヤルを回して閾値をその場で調整できます。

<table role="presentation"><tr>
<td><img src="assets/device.jpg" width="180" alt="Claudial on desk"></td>
<td><img src="assets/alert_demo.gif" width="180" alt="警告デモ（赤フラッシュ＋ビープ）"></td>
</tr></table>

---

## 台座

3Dプリント台座を使うと、USBポートを下にした状態でダイヤルを自立させられます。

> 🖨️ 台座データ: [MakerWorld: M5Stack Dial Rotary Knob Stand](https://makerworld.com/ja/models/763395-m5stack-dial-rotary-knob-stand) by [DaNi 3D Lab](https://makerworld.com/en/@DaNi3DLab) — ありがとうございます！

台座を使う場合は、タッチ長押しで向きをトグルできます（デフォルトは「USB下」）。

---

## ハードウェア

| 項目 | 内容 |
|------|------|
| [M5Stack Dial v1.1](https://docs.m5stack.com/en/core/M5Dial) | 1.28インチ 丸型IPS LCD 240×240、ロータリーエンコーダ + タッチ、ESP32-S3内蔵、BLE 5.0 |

---

## 構成

```
Claudial/
├── firmware/   PlatformIO プロジェクト（M5Stack Dial 用ファームウェア）
└── daemon/     PC 側デーモン（Go、Windows / macOS / Linux）
```

---

## 必要要件

| 項目 | 要件 |
|------|------|
| [Python 3](https://www.python.org/) | `flash.bat` / `flash.sh` でのファームウェア書き込み（PlatformIO を使う場合は不要） |
| [PlatformIO](https://platformio.org/) | ファームウェアのビルド・書き込み（ビルド済みファームウェアを使う場合は不要） |
| [Go 1.26+](https://go.dev/dl/) | デーモンのビルド（ビルド済みバイナリを使う場合は不要） |
| [Claude Code](https://claude.ai/code) | 認証情報の生成（`claude login`） |
| Bluetooth LE 5.0 対応アダプタ | PC 側 BLE 通信 |

---

## セットアップ

### ファームウェア

#### 方法A — ビルド済みファームウェアを書き込む — Windows / Linux（PlatformIO不要）

**Windows**

1. [最新リリース](https://github.com/Moge800/Claudial/releases/latest) から `claudial-firmware.bin` と `flash.bat` の**両方**を同じフォルダにダウンロード
2. M5Stack Dial を USB-C で PC に接続
3. `flash.bat` を実行 — 1台だけ検出できた場合はCOMポートを自動選択、複数または未検出の場合は番号選択または手動入力を促します（Python が必要）

**Linux** — Arch Linux でテスト済み（他ディストリでも動くはずです）

1. [最新リリース](https://github.com/Moge800/Claudial/releases/latest) から `claudial-firmware.bin` と `flash.sh` の**両方**を同じフォルダにダウンロード
2. M5Stack Dial を USB-C で PC に接続
3. そのフォルダで `bash flash.sh` を実行（実行権限の付与は不要）— 複数のシリアルポートがあっても Espressif デバイスを自動選択し、シリアル権限もディストリ別のアドバイス付きでチェックします（Python が必要、esptool は未導入なら自動インストール）

> **macOS:** 方法B（PlatformIO）を使用してください。

> **ポートが見つからない場合**： Windows では [CP210x USB ドライバ](https://www.silabs.com/developers/usb-to-uart-bridge-vcp-drivers) が必要なことがあります。インストール後、ケーブルを差し直してください。

#### 方法B — PlatformIO でビルドして書き込む

1. [Visual Studio Code](https://code.visualstudio.com/) をインストール
2. 拡張機能パネル（`Ctrl+Shift+X`）で **PlatformIO IDE** を検索してインストール
3. 促されたら VS Code を再起動
4. M5Stack Dial を USB-C ケーブルで PC に接続
5. VS Code でこのリポジトリのフォルダを開く（`ファイル → フォルダを開く`）
6. 左サイドバーの **PlatformIO アイコン**（エイリアンのアイコン）をクリック
7. `m5stack-stamps3 → General` の **Upload** をクリック
8. ターミナルに `SUCCESS` が出たら完了（初回は toolchain のダウンロードで1分ほどかかります）

書き込み完了後は USB を抜いてかまいません。通常使用は USB-C 給電（充電器など）＋ BLE 通信です。

### デーモン（PC側）

**事前準備：** [Claude Code](https://claude.ai/code) をインストールし、`claude login` でログインしておいてください。

#### 方法A — ビルド済みバイナリをダウンロード（Go不要）

**Windows:** [最新リリース](https://github.com/Moge800/Claudial/releases/latest) から `claudial-daemon.exe` をダウンロードし、好きな場所に置いて実行するだけです。

**macOS**（Apple シリコン / Intel）: デーモンを置きたいフォルダで、ターミナルから次を実行します。

```bash
curl -L https://github.com/Moge800/Claudial/releases/latest/download/claudial-daemon-macos.tar.gz | tar xz
./claudial-daemon
```

macOS 版は Apple の開発者証明書で署名していません。ブラウザでダウンロードした場合は最初の起動がブロックされるので、「システム設定」→「プライバシーとセキュリティ」で許可してください。

**Linux**（x86_64）: BlueZ が必要です。Raspberry Pi などの ARM では、自分でビルドしてください（方法C）。

```bash
curl -L https://github.com/Moge800/Claudial/releases/latest/download/claudial-daemon-linux-x86_64.tar.gz | tar xz
./claudial-daemon
```

#### 方法B — インストールスクリプト

```
# Windows: install.bat をダブルクリック、またはターミナルで実行
daemon\install.bat
```

`install.bat` では、ダウンロードか自己ビルド（Go必要）かを選択できます。スタートアップ登録や認証チェックも行います。

```
# Linux（Arch でテスト済み）/ macOS（未テスト）
chmod +x daemon/install.sh
./daemon/install.sh
```

`install.sh` は必ずソースからビルドするので、Go が必要です。スタートアップ登録や認証チェックも行います。

#### 方法C — 手動ビルド

```bash
cd daemon
go build -ldflags "-H=windowsgui" -o claudial-daemon.exe .   # Windows
go build -o claudial-daemon .                                  # Linux / macOS
```

> **Linux:** v0.4.0 を Arch Linux で flash → daemon → BLE まで動作確認済みです。現在の Bluetooth ライブラリでの接続と再接続も、Ubuntu 22.04 で確認しました — Linux 対応は [@agricartel](https://github.com/agricartel) さんの貢献です（[#24](https://github.com/Moge800/Claudial/pull/24)）、ありがとうございます！ 他ディストリでも動くはずです — `install.sh` が BlueZ・`bluetooth.service`・グループ権限をチェックします。
> **macOS:** MacBook Air で、手動ビルドしたデーモンの動作（デーモン → BLE）を確認済みです。Keychain からのログイン情報の読み取りと再接続も確認しました。ビルド済みバイナリ（v0.7.1）でも Dial への接続を確認しています。`install.sh` は macOS では未検証です。

> **使用量の取得方法**
> デーモンは15分ごとに、Claude Code の `/usage` コマンドが使っている口から、セッションと週の使用率を取得します。認証には Claude Code のログイン情報を使います。メッセージを送らないので、トークンを消費せず、5時間枠を始めることもありません。この口は公式に文書化されておらず変わる可能性があります。また回数制限を Claude Code 自身の `/usage` と共有するため、間隔は5分より短くできません。取得の合間も、Dial には1分ごとに最新の値を送り直します。

デーモンは **起動したままにしておく必要があります**。
`install.bat` / `install.sh` のスタートアップ登録オプションを使うと PC 起動時に自動起動します。

> **Windows:** デーモンはコンソールウィンドウなしで動作します（`-H=windowsgui` ビルド）。タスクトレイのアイコンとしてのみ表示されます。インストーラ（`install.bat`）は一時的にコンソールウィンドウを開きますが、インストール完了後に閉じます。

**アンインストール（Windows）**

1. トレイアイコンを右クリック → **Quit**
2. インストールフォルダの `claudial-daemon.exe` と `daemon.log` を削除
3. スタートアップショートカットを削除：エクスプローラーで `shell:startup` を開き `Claudial.lnk` を削除

> **ログイン情報の更新について**
> デーモンは Claude Code のログイン情報を `~/.claude/.credentials.json`（macOS では Keychain の `Claude Code-credentials`）から読みます。これは約8時間で期限が切れ、これを更新するのはターミナルで動く Claude Code（`claude`）だけです。Claude デスクトップアプリはログイン情報を別の場所に保存します。Dial がオフライン画面になり、ログに `No usable token` と出ていたら、ターミナルで `claude` を一度起動してください（`claude login` でも構いません）。1分以内にデーモンが新しいログイン情報を読み込みます。

**macOS で Dial を交換した場合**

macOS は接続済みBLE機器をCoreBluetooth UUIDで記憶します。Dialを交換した後もデーモンが古い機器を待ち続ける場合は、デーモンを終了し、保存済みUUIDを消去してから再起動してください。

```bash
./claudial-daemon --forget-device
```

次回の通常起動時に交換後のDialを再発見し、新しいUUIDを保存します。通常の接続タイムアウトだけでは保存済みUUIDを自動破棄しません。圏外と機器交換を判別できず、現在のBluetooth依存ライブラリではmacOSの反復スキャンにメモリリークがあるためです。

macOSでは、保存済み機器が一度もない状態で発見に失敗した場合、再試行間隔は5秒から最大1時間まで段階的に延長されます。デーモンを再起動すると、すぐにスキャンを再試行します。WindowsとLinuxでは従来の5秒間隔を維持します。

**設定（任意）**

`daemon/.env.example` を `daemon/.env` にコピーして編集してください。

```env
CLAUDIAL_DEVICE_NAME=Claudial    # BLE デバイス名（ファームウェアと合わせる）
CLAUDIAL_POLL_INTERVAL=900       # 使用量の取得間隔（秒、最小 300）
CLAUDIAL_SCAN_TIMEOUT=15         # BLE スキャンタイムアウト（秒）
CLAUDIAL_LOG_MAX_MB=5            # daemon.log の上限（MB）。超えたら daemon.log.1 に退避（古い世代は1つだけ）
```

> **設定の変更はデーモン再起動後に反映されます。** Windows では Quit → 再起動してください（システムトレイの **Open Config** のツールチップにも記載されています）。

---

## 操作方法

### 警告リミットの設定

ロータリーダイヤルがこのデバイスの核心です。アプリも設定ファイルも不要で、本体だけで警告閾値をリアルタイムに変更できます。

1. タッチを**短押し**して編集対象を選ぶ — **セッション**または**週間**（選択中はディスプレイ上でハイライト表示）
2. **ダイヤルを回して**閾値を **±1% ずつ**上下に調整
3. 設定値は**操作を止めてから約1秒後に不揮発性ストレージ（NVS）へ保存** — 電源を切っても再起動しても維持され、reflash 不要（調整直後の電源断には注意）

> **例：** セッションリミットを 80% に設定 → 75% で短いビープ音、80% 到達で画面赤フラッシュ＋連続ビープ

### 操作一覧

| 操作 | 動作 |
|------|------|
| ダイヤル回転 | 編集中のリミット値を ±1% |
| タッチ（短押し） | 編集対象をセッション / 週間で切り替え |
| タッチ（警告中） | 警告音をミュート |
| タッチ（1秒長押し） | 画面を180°反転して再起動 |

### 画面の向き

向き設定は NVS（不揮発性ストレージ）に保存されるため、電源を切っても維持されます。reflash は不要です。

| 向き | 用途 |
|------|------|
| USB下（デフォルト） | 3Dプリント台座使用時 |
| USB上 | ケーブル吊り下げ / USB直差し |

タッチを1秒長押しすると向きが切り替わり、ビープ音の後に自動で再起動します。

---

## 警告動作

| 使用率 | 動作 |
|--------|------|
| リミット −5% | ピピッ（初回のみ） |
| リミット到達 | 画面赤フラッシュ + ピーピー繰り返し |
| タッチ | 警告音をミュート（使用率がリミット以下に戻るまで） |

---

## BLE プロトコル

Claudial 固有の UUID を使用しています（RFC 4122 v4、ベース `29590732-a70c-4ea9-a739-…`）。

| 項目 | UUID |
|------|------|
| Service | `29590732-a70c-4ea9-a739-000000000001` |
| RX Characteristic (write) | `29590732-a70c-4ea9-a739-000000000002` |
| TX Characteristic (notify) | `29590732-a70c-4ea9-a739-000000000003` |

JSON ペイロード（daemon → device）:

```json
{ "s": 45, "sr": 120, "w": 28, "wr": 7200, "pi": 60, "ok": true, "st": false }
```

| フィールド | 意味 |
|-----------|------|
| `s` | セッション使用率 (%) |
| `sr` | セッションリセットまでの時間 (分) |
| `w` | 週間使用率 (%) |
| `wr` | 週間リセットまでの時間 (分) |
| `pi` | 次の送信までの秒数（60以下）— デバイスがオフライン判定タイムアウトを動的算出するために使用（`pi×2+30s`）|
| `ok` | 取得成功フラグ（`false` = トークンエラー → 即オフライン画面）|
| `st` | 古い値フラグ — レート制限中など前回cached値を送るとき `true`。デバイスはゲージ色を暗くして表示 |

---

## ライセンス

MIT — [LICENSE](LICENSE) 参照。

[Clawdmeter](https://github.com/HermannBjorgvin/Clawdmeter) by [@HermannBjorgvin](https://github.com/HermannBjorgvin) にインスパイアされています。使用量の取得方法は同プロジェクトを参考にしています。BLE UUID やその他の実装は独自のものです。
