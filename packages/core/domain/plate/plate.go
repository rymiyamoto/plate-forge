package plate

type Part struct {
	Name string
	// Bambu Studio の extruder 番号に合わせて 1 始まり
	Filament int
	// mesh.Box と同じ並び。土台の底面が z=0、xy の中心が原点で、3MF に書くときは正の象限へ動かす
	Positions []float32
}

const (
	PartBase = "base"
	PartLogo = "logo"
	PartText = "text"
	// 台座に差すタブの、土台の上に重ねる分
	PartTab = "tab"
)
