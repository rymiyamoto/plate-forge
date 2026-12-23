package outline

// 単位は作り手しだい（SVG ならユーザー単位、押し出す前には mm）。Y が上
type Point struct{ X, Y float64 }

// 閉じた輪。終点に始点を繰り返さない
type Ring []Point

type Rect struct{ MinX, MinY, MaxX, MaxY float64 }

type FillRule int

const (
	NonZero FillRule = iota
	EvenOdd
)

// 輪どうしの重なりは Rule で決まる
type Area struct {
	Rings []Ring
	Rule  FillRule
}

// 1 つの図形の塗り
type Fill struct {
	Rings []Ring
	Rule  FillRule
	// この形の外を捨てる。nil なら捨てない
	Mask *Area
	// 曲線を折れ線にしたときのずれの上限（Rings と同じ単位。Mask の曲線も含む）。直線だけなら 0
	Tolerance float64
	// 自身は残らず、先に描いた塗りをこの形に切り抜く。後に描いた塗りは切り抜かない
	Cutout bool
}
