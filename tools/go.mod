module github.com/rymiyamoto/plate-forge/tools

// packages/core と同じく、上流でサポート中の最古のバージョンにしている（2026-12 時点で 1.26）。
// CI の setup-go はこの行を読む。1.26.0 と書くと、パッチのバージョンまで固定されて新しいものが入らない
go 1.26

require (
	github.com/BurntSushi/toml v1.6.0
	go.yaml.in/yaml/v3 v3.0.6
)
