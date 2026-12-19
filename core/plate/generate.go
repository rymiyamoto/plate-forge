package plate

// Part is one coloured body of the plate.
// Positions is a non-indexed triangle list (x, y, z per vertex, in mm),
// ready to be handed to a three.js BufferGeometry.
type Part struct {
	Name      string
	Filament  int
	Positions []float32
}

// Part names.
const (
	PartBase   = "base"
	PartRaised = "raised"
)

// Result is the output of Generate.
type Result struct {
	Parts    []Part
	Warnings []string
}

// Generate builds the plate meshes.
//
// TODO: extrude the logo (SVG) and text on top of the base. For now it only
// builds the base so that the pipeline from the UI to the preview works.
func Generate(p Params, svg []byte) (Result, error) {
	warnings, err := p.Validate()
	if err != nil {
		return Result{}, err
	}
	_ = svg
	base := Part{
		Name:      PartBase,
		Filament:  1,
		Positions: box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM),
	}
	return Result{Parts: []Part{base}, Warnings: warnings}, nil
}

// box returns the 12 triangles of an axis-aligned box with outward
// (counter-clockwise) winding.
func box(x0, y0, z0, x1, y1, z1 float64) []float32 {
	v := [8][3]float64{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
		{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1},
	}
	quads := [6][4]int{
		{0, 3, 2, 1}, // bottom (-z)
		{4, 5, 6, 7}, // top (+z)
		{0, 1, 5, 4}, // front (-y)
		{2, 3, 7, 6}, // back (+y)
		{1, 2, 6, 5}, // right (+x)
		{3, 0, 4, 7}, // left (-x)
	}
	out := make([]float32, 0, 6*2*3*3)
	for _, q := range quads {
		for _, i := range [6]int{q[0], q[1], q[2], q[0], q[2], q[3]} {
			out = append(out, float32(v[i][0]), float32(v[i][1]), float32(v[i][2]))
		}
	}
	return out
}
