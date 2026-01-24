package geometry

// Geometry type constants
const (
	GeomTypePoint   = 1
	GeomTypeLine    = 2
	GeomTypePolygon = 3
)

// Operation type constants for draw commands
const (
	OpEnd       = 0
	OpMoveTo    = 1
	OpLineTo    = 2
	OpClosePath = 7
)

// Draw represents a single drawing command with coordinates.
// This corresponds to the C++ draw struct in geometry.hpp.
type Draw struct {
	X         int64
	Y         int64
	Op        int8
	Necessary int8
}

// NewDraw creates a new Draw with the given operation and coordinates.
func NewDraw(op int8, x, y int64) Draw {
	return Draw{
		X:         x,
		Y:         y,
		Op:        op,
		Necessary: 0,
	}
}

// Less returns true if d is less than other (for sorting).
func (d Draw) Less(other Draw) bool {
	if d.Y < other.Y || (d.Y == other.Y && d.X < other.X) {
		return true
	}
	return false
}

// Equal returns true if d and other have the same coordinates.
func (d Draw) Equal(other Draw) bool {
	return d.Y == other.Y && d.X == other.X
}

// DrawVec is a slice of Draw commands representing a geometry.
type DrawVec []Draw

// Clone creates a deep copy of the DrawVec.
func (dv DrawVec) Clone() DrawVec {
	if dv == nil {
		return nil
	}
	result := make(DrawVec, len(dv))
	copy(result, dv)
	return result
}

// BBox calculates the bounding box of the geometry.
// Returns minX, minY, maxX, maxY.
func (dv DrawVec) BBox() (minX, minY, maxX, maxY int64) {
	if len(dv) == 0 {
		return 0, 0, 0, 0
	}

	minX = dv[0].X
	minY = dv[0].Y
	maxX = dv[0].X
	maxY = dv[0].Y

	for _, d := range dv {
		if d.Op == OpMoveTo || d.Op == OpLineTo {
			if d.X < minX {
				minX = d.X
			}
			if d.X > maxX {
				maxX = d.X
			}
			if d.Y < minY {
				minY = d.Y
			}
			if d.Y > maxY {
				maxY = d.Y
			}
		}
	}
	return
}
