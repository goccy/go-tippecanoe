package geometry

import (
	"math"
)

// GetArea calculates the signed area of a polygon ring using the shoelace formula.
// Positive area indicates counter-clockwise winding (outer ring in MVT).
// Negative area indicates clockwise winding (inner ring/hole in MVT).
func GetArea(geom DrawVec, start, end int) float64 {
	if end <= start {
		return 0
	}

	// Use the first point as base to reduce precision loss
	bx := geom[start].X
	by := geom[start].Y

	var area float64
	n := end - start

	for k := range n {
		nextK := (k + 1) % n
		area += float64(geom[start+k].X-bx) * float64(geom[start+nextK].Y-by)
		area -= float64(geom[start+k].Y-by) * float64(geom[start+nextK].X-bx)
	}

	return area / 2
}

// GetMultiPolygonArea calculates the total area of a multi-polygon.
// Outer rings contribute positively, inner rings (holes) contribute negatively.
func GetMultiPolygonArea(geom DrawVec) float64 {
	var total float64

	for i := 0; i < len(geom); i++ {
		if geom[i].Op == OpMoveTo {
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}
			total += GetArea(geom, i, j)
			i = j - 1
		}
	}

	return total
}

// IsClockwise returns true if the polygon ring has clockwise winding.
func IsClockwise(geom DrawVec, start, end int) bool {
	return GetArea(geom, start, end) < 0
}

// IsCounterClockwise returns true if the polygon ring has counter-clockwise winding.
func IsCounterClockwise(geom DrawVec, start, end int) bool {
	return GetArea(geom, start, end) > 0
}

// ReverseRing reverses the order of points in a polygon ring.
func ReverseRing(geom DrawVec, start, end int) {
	for i, j := start, end-1; i < j; i, j = i+1, j-1 {
		geom[i], geom[j] = geom[j], geom[i]
	}
	// Fix the ops after reversal
	if end > start {
		geom[start].Op = OpMoveTo
		for k := start + 1; k < end; k++ {
			geom[k].Op = OpLineTo
		}
	}
}

// Centroid calculates the centroid of a polygon ring.
func Centroid(geom DrawVec, start, end int) (x, y int64) {
	if end <= start {
		return 0, 0
	}

	var sumX, sumY int64
	count := int64(end - start)

	for i := start; i < end; i++ {
		if geom[i].Op == OpMoveTo || geom[i].Op == OpLineTo {
			sumX += geom[i].X
			sumY += geom[i].Y
		}
	}

	if count > 0 {
		return sumX / count, sumY / count
	}
	return 0, 0
}

// CenterOfMass calculates the center of mass of a polygon ring.
// This is more accurate than the centroid for irregularly shaped polygons.
func CenterOfMass(geom DrawVec, start, end int) (x, y float64) {
	if end-start < 3 {
		cx, cy := Centroid(geom, start, end)
		return float64(cx), float64(cy)
	}

	// Get centroid as translation point to prevent precision loss
	cx, cy := Centroid(geom, start, end)
	tx, ty := float64(cx), float64(cy)

	var sx, sy, sArea float64

	for i := start; i < end-1; i++ {
		xi := float64(geom[i].X) - tx
		yi := float64(geom[i].Y) - ty
		xj := float64(geom[i+1].X) - tx
		yj := float64(geom[i+1].Y) - ty

		a := xi*yj - xj*yi
		sArea += a
		sx += (xi + xj) * a
		sy += (yi + yj) * a
	}

	if sArea == 0 {
		return tx, ty
	}

	area := sArea * 0.5
	areaFactor := 1.0 / (6.0 * area)

	return tx + areaFactor*sx, ty + areaFactor*sy
}

// PointInPolygon tests if a point is inside a polygon ring using the ray casting algorithm.
// Based on the PNPOLY algorithm by W. Randolph Franklin.
func PointInPolygon(geom DrawVec, start, nvert int, testX, testY int64) bool {
	c := false

	for i := range nvert {
		j := (i + nvert - 1) % nvert
		yi := geom[start+i].Y
		yj := geom[start+j].Y
		xi := geom[start+i].X
		xj := geom[start+j].X

		if ((yi > testY) != (yj > testY)) &&
			(testX < (xj-xi)*(testY-yi)/(yj-yi)+xi) {
			c = !c
		}
	}

	return c
}

// PointInMultiPolygon tests if a point is inside a multi-polygon.
// Handles holes correctly (inside a hole means outside the polygon).
func PointInMultiPolygon(geom DrawVec, testX, testY int64) bool {
	found := false

	for i := 0; i < len(geom); i++ {
		if geom[i].Op == OpMoveTo {
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}

			if PointInPolygon(geom, i, j-i, testX, testY) {
				found = !found
			}
			i = j - 1
		}
	}

	return found
}

// DistanceFromLine calculates the perpendicular distance from a point to a line segment.
func DistanceFromLine(pointX, pointY, segAX, segAY, segBX, segBY int64) float64 {
	p2x := segBX - segAX
	p2y := segBY - segAY

	// Use integer arithmetic with downshift to avoid overflow
	something := float64((p2x/4)*(p2x/8)+(p2y/4)*(p2y/8)) * 32.0

	var u float64
	if something != 0 {
		u = float64((pointX-segAX)/4*(p2x/8)+(pointY-segAY)/4*(p2y/8)) * 32.0 / something
	}

	if u >= 1 {
		u = 1
	} else if u <= 0 {
		u = 0
	}

	x := float64(segAX) + u*float64(p2x)
	y := float64(segAY) + u*float64(p2y)

	dx := x - float64(pointX)
	dy := y - float64(pointY)

	return math.Round(math.Sqrt(dx*dx+dy*dy)*16.0) / 16.0
}

// ClosePolygon ensures all polygon rings are closed by adding a closing LineTo
// if the last point doesn't match the first point of each ring.
func ClosePolygon(geom DrawVec) DrawVec {
	out := make(DrawVec, 0, len(geom))

	for i := 0; i < len(geom); i++ {
		switch geom[i].Op {
		case OpMoveTo:
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}

			// Copy the ring
			for k := i; k < j; k++ {
				out = append(out, geom[k])
			}

			// Close if not already closed
			if j > i+1 {
				first := geom[i]
				last := geom[j-1]
				if first.X != last.X || first.Y != last.Y {
					out = append(out, NewDraw(OpLineTo, first.X, first.Y))
				}
			}

			i = j - 1

		case OpClosePath:
			// Convert ClosePath to explicit LineTo
			// Find the start of this ring
			startIdx := len(out) - 1
			for startIdx >= 0 && out[startIdx].Op != OpMoveTo {
				startIdx--
			}
			if startIdx >= 0 {
				out = append(out, NewDraw(OpLineTo, out[startIdx].X, out[startIdx].Y))
			}

		default:
			out = append(out, geom[i])
		}
	}

	return out
}

// FixPolygon fixes polygon winding order and ensures rings are closed.
// Outer rings should have positive area (counter-clockwise in screen coordinates).
// Inner rings (holes) should have negative area (clockwise in screen coordinates).
func FixPolygon(geom DrawVec) DrawVec {
	out := make(DrawVec, 0, len(geom))
	outer := true

	for i := 0; i < len(geom); i++ {
		if geom[i].Op == OpClosePath {
			outer = true
			continue
		}

		if geom[i].Op == OpMoveTo {
			// Find the end of the ring
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}

			if j-i < 1 {
				outer = false
				i = j - 1
				continue
			}

			// Make a copy of the ring and close it if needed
			ring := make(DrawVec, 0, j-i+1)
			for k := i; k < j; k++ {
				ring = append(ring, geom[k])
			}

			// Close the ring if not closed
			if len(ring) > 1 && (ring[0].X != ring[len(ring)-1].X || ring[0].Y != ring[len(ring)-1].Y) {
				ring = append(ring, NewDraw(OpLineTo, ring[0].X, ring[0].Y))
			}

			// Ensure at least 4 points
			for len(ring) < 4 {
				ring = append(ring, ring[0])
			}

			// Check winding order
			area := GetArea(ring, 0, len(ring))
			needsReverse := false

			// Outer rings should have positive area, inner rings negative
			if outer {
				if area < 0 {
					needsReverse = true
				}
			} else {
				if area > 0 {
					needsReverse = true
				}
			}

			if needsReverse {
				ReverseRing(ring, 0, len(ring))
			}

			// Copy to output
			out = append(out, ring...)

			i = j - 1
			outer = false
		}
	}

	return out
}

// FindRings separates a DrawVec into individual rings.
func FindRings(geom DrawVec) []DrawVec {
	var rings []DrawVec

	for i := 0; i < len(geom); i++ {
		if geom[i].Op == OpMoveTo {
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}

			ring := make(DrawVec, j-i)
			copy(ring, geom[i:j])
			rings = append(rings, ring)

			i = j - 1
		}
	}

	return rings
}

// MergeRings combines multiple rings into a single DrawVec.
func MergeRings(rings []DrawVec) DrawVec {
	var total int
	for _, ring := range rings {
		total += len(ring)
	}

	out := make(DrawVec, 0, total)
	for _, ring := range rings {
		out = append(out, ring...)
	}

	return out
}
