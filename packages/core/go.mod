module github.com/rymiyamoto/plate-forge/packages/core

// 上流でサポート中の最古のバージョンにしている（2026-12 時点で 1.26）。1.26 と書くと、x/image の go 行（1.26.0）より
// 古いとみなされる
go 1.26.0

require golang.org/x/image v0.49.0

require golang.org/x/text v0.45.0 // indirect
