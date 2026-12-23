package png

// 標準ライブラリの zlib と比べるために、画素にせずに展開する。most は出てくる量の上限
func Inflate(data []byte, most int) ([]byte, error) {
	z, err := newInflater(data)
	if err != nil {
		return nil, err
	}
	out := make([]byte, most)
	n, err := z.fill(out)
	if err != nil {
		return nil, err
	}
	return out[:n], z.finish()
}
