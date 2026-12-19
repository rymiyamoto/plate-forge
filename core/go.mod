module github.com/rymiyamoto/plate-forge/core

// go 行は必要な最低の版。上流でサポート中の最古が 1.26（2026-12 時点）なので 1.26 にしている。
// TinyGo 0.42 が受け付ける Go は 1.25〜1.27 なので、CI の TinyGo ジョブで使う Go はその範囲にする
go 1.26
