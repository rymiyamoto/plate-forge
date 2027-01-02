package threemf

import (
	"encoding/binary"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/checksum"
)

type file struct {
	name string
	data []byte
}

const (
	localHeader   = "PK\x03\x04"
	centralHeader = "PK\x01\x02"
	endOfCentral  = "PK\x05\x06"

	// 無圧縮のファイルを読むのに要るバージョン（1.0）
	version = 10
	// 1980-01-01。0 は月と日が 0 になり、日付として正しくない
	date = 1<<5 | 1
)

// 無圧縮の zip。archive/zip（compress/flate を含む）にすると、WASM がさらに約 180 KB 大きくなる。
// 同じ入力から同じバイト列になるよう、作った日時は入れない
func archive(files []file) []byte {
	table := checksum.NewTable()
	var out, central []byte
	for _, f := range files {
		// ローカルヘッダーとセントラルディレクトリで共通の部分
		var common []byte
		common = appendUint16(common, version, 0, 0, 0, date)
		common = binary.LittleEndian.AppendUint32(common, table.Sum(f.data))
		common = appendLen(common, f.data)
		common = appendLen(common, f.data)
		common = appendUint16(common, uint16(len(f.name)), 0) //nolint:gosec // 名前はこのパッケージの短い定数だけ

		central = append(central, centralHeader...)
		central = appendUint16(central, version)
		central = append(central, common...)
		// コメント、ディスクの番号、内部の属性と、4 バイトの外部の属性
		central = appendUint16(central, 0, 0, 0, 0, 0)
		central = appendLen(central, out)
		central = append(central, f.name...)

		out = append(out, localHeader...)
		out = append(out, common...)
		out = append(out, f.name...)
		out = append(out, f.data...)
	}
	count := uint16(len(files)) //nolint:gosec // 渡すのは 4 つだけ
	start := out
	out = append(out, central...)
	out = append(out, endOfCentral...)
	out = appendUint16(out, 0, 0, count, count)
	out = appendLen(out, central)
	out = appendLen(out, start)
	return appendUint16(out, 0)
}

func appendUint16(out []byte, values ...uint16) []byte {
	for _, v := range values {
		out = binary.LittleEndian.AppendUint16(out, v)
	}
	return out
}

func appendLen(out, data []byte) []byte {
	return binary.LittleEndian.AppendUint32(out, uint32(len(data))) //nolint:gosec // WASM のメモリは 4 GiB まで
}
