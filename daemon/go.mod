module github.com/Moge800/Clawdial/daemon

go 1.26

require (
	github.com/getlantern/systray v1.2.2
	github.com/joho/godotenv v1.5.1
	golang.org/x/sys v0.23.0
	// v0.15.0 は Windows のスキャン中にメモリが漏れ（tinygo-org/bluetooth#451）、v0.16.0 は Dial の切断時に落ちる（#481）。
	// 変えるときはスキャン中のメモリと、Dial の電源を入れ直したときの再接続を確かめること。
	// v0.15.0 leaks memory while scanning on Windows (tinygo-org/bluetooth#451) and v0.16.0 crashes when the Dial
	// disconnects (#481). Before changing it, re-measure scan memory and check a reconnect after power-cycling the Dial.
	tinygo.org/x/bluetooth v0.17.0
)

require (
	github.com/getlantern/context v0.0.0-20190109183933-c447772a6520 // indirect
	github.com/getlantern/errors v0.0.0-20190325191628-abdb3e3e36f7 // indirect
	github.com/getlantern/golog v0.0.0-20190830074920-4ef2e798c2d7 // indirect
	github.com/getlantern/hex v0.0.0-20190417191902-c6586a6fe0b7 // indirect
	github.com/getlantern/hidden v0.0.0-20190325191715-f02dbb02be55 // indirect
	github.com/getlantern/ops v0.0.0-20190325191751-d70cb0d6f85f // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/go-stack/stack v1.8.0 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	github.com/oxtoacart/bpool v0.0.0-20190530202638-03653db5a59c // indirect
	github.com/saltosystems/winrt-go v0.0.0-20261015065339-8ef619c103a3 // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/soypat/cyw43439 v0.2.0 // indirect
	github.com/soypat/lneto v0.4.0 // indirect
	github.com/soypat/seqs v0.0.0-20260125140838-2c1c6b1bd69e // indirect
	github.com/tinygo-org/cbgo v0.1.0 // indirect
	github.com/tinygo-org/pio v0.3.0 // indirect
	golang.org/x/exp v0.0.0-20260727155853-b88d891fe743 // indirect
	tinygo.org/x/espradio v0.5.0 // indirect
)
