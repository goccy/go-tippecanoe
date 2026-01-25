package geometry

// Clipping region codes (Cohen-Sutherland algorithm)
const (
	clipInside = 0
	clipLeft   = 1
	clipRight  = 2
	clipBottom = 4
	clipTop    = 8
)

// computeOutCode computes the Cohen-Sutherland outcode for a point.
func computeOutCode(x, y, xmin, ymin, xmax, ymax int64) int {
	code := clipInside

	if x < xmin {
		code |= clipLeft
	} else if x > xmax {
		code |= clipRight
	}

	if y < ymin {
		code |= clipBottom
	} else if y > ymax {
		code |= clipTop
	}

	return code
}

// ClipLine clips a line segment to a bounding box using Cohen-Sutherland algorithm.
// Returns:
//   - 0: line is completely outside
//   - 1: line is completely inside (unchanged)
//   - >1: line was clipped
func ClipLine(x0, y0, x1, y1 *int64, xmin, ymin, xmax, ymax int64) int {
	outcode0 := computeOutCode(*x0, *y0, xmin, ymin, xmax, ymax)
	outcode1 := computeOutCode(*x1, *y1, xmin, ymin, xmax, ymax)
	accept := 0
	changed := 0

	for {
		if (outcode0 | outcode1) == 0 {
			// Both points inside - trivially accept
			accept = 1
			break
		} else if (outcode0 & outcode1) != 0 {
			// Both points share an outside zone - trivially reject
			break
		} else {
			// Calculate the line segment to clip
			x := *x0
			y := *y0

			// Pick an outside point
			outcodeOut := outcode0
			if outcodeOut == 0 {
				outcodeOut = outcode1
			}

			// Find intersection point
			if (outcodeOut & clipTop) != 0 {
				x = *x0 + (*x1-*x0)*(ymax-*y0)/(*y1-*y0)
				y = ymax
			} else if (outcodeOut & clipBottom) != 0 {
				x = *x0 + (*x1-*x0)*(ymin-*y0)/(*y1-*y0)
				y = ymin
			} else if (outcodeOut & clipRight) != 0 {
				y = *y0 + (*y1-*y0)*(xmax-*x0)/(*x1-*x0)
				x = xmax
			} else if (outcodeOut & clipLeft) != 0 {
				y = *y0 + (*y1-*y0)*(xmin-*x0)/(*x1-*x0)
				x = xmin
			}

			// Update the point and outcode
			if outcodeOut == outcode0 {
				*x0 = x
				*y0 = y
				outcode0 = computeOutCode(*x0, *y0, xmin, ymin, xmax, ymax)
				changed = 2
			} else {
				*x1 = x
				*y1 = y
				outcode1 = computeOutCode(*x1, *y1, xmin, ymin, xmax, ymax)
				changed = 2
			}
		}
	}

	if accept != 0 {
		if changed != 0 {
			return changed
		}
		return 1
	}
	return 0
}

// ClipPoint clips points to a bounding box.
// Points outside the box are removed.
func ClipPoint(geom DrawVec, minX, minY, maxX, maxY int64) DrawVec {
	out := make(DrawVec, 0, len(geom))

	for _, d := range geom {
		if d.X >= minX && d.Y >= minY && d.X <= maxX && d.Y <= maxY {
			out = append(out, d)
		}
	}

	return out
}

// ClipPointZoom clips points to a tile at the given zoom level with buffer.
func ClipPointZoom(geom DrawVec, z int, buffer int64) DrawVec {
	var minVal int64 = 0
	area := int64(1) << (32 - z)

	minVal -= buffer * area / 256
	maxVal := area + buffer*area/256

	return ClipPoint(geom, minVal, minVal, maxVal, maxVal)
}

// ClipLines clips line strings to a bounding box.
func ClipLines(geom DrawVec, minX, minY, maxX, maxY int64) DrawVec {
	out := make(DrawVec, 0, len(geom))

	for i := range len(geom) {
		if i > 0 && (geom[i-1].Op == OpMoveTo || geom[i-1].Op == OpLineTo) && geom[i].Op == OpLineTo {
			x1 := geom[i-1].X
			y1 := geom[i-1].Y
			x2 := geom[i].X
			y2 := geom[i].Y

			c := ClipLine(&x1, &y1, &x2, &y2, minX, minY, maxX, maxY)

			if c > 1 {
				// Line was clipped
				out = append(out, NewDraw(OpMoveTo, x1, y1))
				out = append(out, NewDraw(OpLineTo, x2, y2))
				out = append(out, NewDraw(OpMoveTo, geom[i].X, geom[i].Y))
			} else if c == 1 {
				// Line unchanged
				out = append(out, geom[i])
			} else {
				// Line completely outside
				out = append(out, NewDraw(OpMoveTo, geom[i].X, geom[i].Y))
			}
		} else {
			out = append(out, geom[i])
		}
	}

	return out
}

// ClipLinesZoom clips lines to a tile at the given zoom level with buffer.
func ClipLinesZoom(geom DrawVec, z int, buffer int64) DrawVec {
	var minVal int64 = 0
	area := int64(1) << (32 - z)

	minVal -= buffer * area / 256
	maxVal := area + buffer*area/256

	return ClipLines(geom, minVal, minVal, maxVal, maxVal)
}

// PointWithinTile checks if a point is within the tile boundaries.
func PointWithinTile(x, y int64, z int) bool {
	area := int64(1) << (32 - z)
	return x >= 0 && y >= 0 && x < area && y < area
}

// QuickCheck performs a quick bounding box check against tile boundaries.
// Returns:
//   - -1: completely outside
//   - 0: possibly intersecting (needs detailed check)
//   - 1: completely inside
func QuickCheck(bbox [4]int64, z int, buffer int64) int {
	area := int64(1) << (32 - z)
	clipBuffer := buffer * area / 256

	minX := -clipBuffer
	minY := -clipBuffer
	maxX := area + clipBuffer
	maxY := area + clipBuffer

	// Completely outside
	if bbox[2] < minX || bbox[0] > maxX || bbox[3] < minY || bbox[1] > maxY {
		return -1
	}

	// Completely inside
	if bbox[0] >= minX && bbox[2] <= maxX && bbox[1] >= minY && bbox[3] <= maxY {
		return 1
	}

	// Possibly intersecting
	return 0
}

// RemoveNoop removes redundant geometry operations.
func RemoveNoop(geom DrawVec, geomType int, shift int) DrawVec {
	out := make(DrawVec, 0, len(geom))

	for i, d := range geom {
		// Skip consecutive duplicates for line/polygon types
		if i > 0 && d.Op == OpLineTo {
			prev := geom[i-1]
			// Check if same as previous point (after shift)
			if shift > 0 {
				if (d.X >> shift) == (prev.X >> shift) && (d.Y >> shift) == (prev.Y >> shift) {
					continue
				}
			} else {
				if d.X == prev.X && d.Y == prev.Y {
					continue
				}
			}
		}

		// For points, just copy
		if geomType == GeomTypePoint {
			out = append(out, d)
			continue
		}

		out = append(out, d)
	}

	return out
}

// ToTileScale converts world coordinates to tile-local coordinates.
// Uses rounding instead of truncation to match tippecanoe's output.
func ToTileScale(geom DrawVec, z, detail int) DrawVec {
	out := make(DrawVec, len(geom))
	shift := 32 - z - detail

	// Handle edge case where shift is 0 or negative
	if shift <= 0 {
		// No shift needed (or left shift for negative)
		leftShift := -shift
		for i, d := range geom {
			out[i] = Draw{
				X:         d.X << leftShift,
				Y:         d.Y << leftShift,
				Op:        d.Op,
				Necessary: d.Necessary,
			}
		}
		return out
	}

	half := int64(1) << (shift - 1) // For rounding: add 0.5 * divisor

	for i, d := range geom {
		// Round by adding half before shifting (equivalent to round(x / 2^shift))
		out[i] = Draw{
			X:         (d.X + half) >> shift,
			Y:         (d.Y + half) >> shift,
			Op:        d.Op,
			Necessary: d.Necessary,
		}
	}

	return out
}

// FromTileScale converts tile-local coordinates back to world coordinates.
func FromTileScale(geom DrawVec, z, detail int) DrawVec {
	out := make(DrawVec, len(geom))

	for i, d := range geom {
		out[i] = Draw{
			X:         d.X << (32 - z - detail),
			Y:         d.Y << (32 - z - detail),
			Op:        d.Op,
			Necessary: d.Necessary,
		}
	}

	return out
}

// point represents a floating-point point for clipping calculations.
type point struct {
	x, y float64
}

// inside checks if a point is inside the clipping boundary for a given edge.
// edge: 0=top, 1=right, 2=bottom, 3=left
func inside(p point, edge int, minX, minY, maxX, maxY float64) bool {
	switch edge {
	case 0: // top (y > minY)
		return p.y > minY
	case 1: // right (x < maxX)
		return p.x < maxX
	case 2: // bottom (y < maxY)
		return p.y < maxY
	case 3: // left (x > minX)
		return p.x > minX
	}
	return false
}

// intersect calculates the intersection point of a line segment with a clipping edge.
func intersect(a, b point, edge int, minX, minY, maxX, maxY float64) point {
	switch edge {
	case 0: // top
		return point{
			x: a.x + (b.x-a.x)*(minY-a.y)/(b.y-a.y),
			y: minY,
		}
	case 1: // right
		return point{
			x: maxX,
			y: a.y + (b.y-a.y)*(maxX-a.x)/(b.x-a.x),
		}
	case 2: // bottom
		return point{
			x: a.x + (b.x-a.x)*(maxY-a.y)/(b.y-a.y),
			y: maxY,
		}
	case 3: // left
		return point{
			x: minX,
			y: a.y + (b.y-a.y)*(minX-a.x)/(b.x-a.x),
		}
	}
	return a
}

// clipPolygonRing clips a single polygon ring using Sutherland-Hodgman algorithm.
func clipPolygonRing(ring []point, minX, minY, maxX, maxY float64) []point {
	output := ring

	// Clip against each of the four edges
	for edge := range 4 {
		if len(output) == 0 {
			return nil
		}

		input := output
		output = make([]point, 0, len(input)*2)

		s := input[len(input)-1]

		for _, e := range input {
			if inside(e, edge, minX, minY, maxX, maxY) {
				if !inside(s, edge, minX, minY, maxX, maxY) {
					// S is outside, E is inside - add intersection
					output = append(output, intersect(s, e, edge, minX, minY, maxX, maxY))
				}
				// E is inside - add E
				output = append(output, e)
			} else if inside(s, edge, minX, minY, maxX, maxY) {
				// S is inside, E is outside - add intersection
				output = append(output, intersect(s, e, edge, minX, minY, maxX, maxY))
			}
			s = e
		}
	}

	// Close the polygon if needed
	if len(output) > 0 {
		if output[0].x != output[len(output)-1].x || output[0].y != output[len(output)-1].y {
			output = append(output, output[0])
		}
	}

	// Check for degenerate polygon
	if len(output) < 3 {
		return nil
	}

	return output
}

// ClipPolygon clips a polygon to a bounding box using Sutherland-Hodgman algorithm.
func ClipPolygon(geom DrawVec, minX, minY, maxX, maxY int64) DrawVec {
	out := make(DrawVec, 0, len(geom))

	fMinX := float64(minX)
	fMinY := float64(minY)
	fMaxX := float64(maxX)
	fMaxY := float64(maxY)

	for i := 0; i < len(geom); i++ {
		if geom[i].Op == OpMoveTo {
			// Find the end of the ring
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}

			// Convert to float points
			ring := make([]point, 0, j-i)
			for k := i; k < j; k++ {
				ring = append(ring, point{
					x: float64(geom[k].X),
					y: float64(geom[k].Y),
				})
			}

			// Clip the ring
			clipped := clipPolygonRing(ring, fMinX, fMinY, fMaxX, fMaxY)

			// Convert back to DrawVec
			if len(clipped) >= 3 {
				for k, p := range clipped {
					x := int64(p.x + 0.5) // Round
					y := int64(p.y + 0.5)
					if p.x < 0 {
						x = int64(p.x - 0.5)
					}
					if p.y < 0 {
						y = int64(p.y - 0.5)
					}

					if k == 0 {
						out = append(out, NewDraw(OpMoveTo, x, y))
					} else {
						out = append(out, NewDraw(OpLineTo, x, y))
					}
				}
				// Add ClosePath at the end of the ring
				out = append(out, NewDraw(OpClosePath, 0, 0))
			}

			i = j - 1
		}
	}

	return out
}

// ClipPolygonZoom clips a polygon to a tile at the given zoom level with buffer.
func ClipPolygonZoom(geom DrawVec, z int, buffer int64) DrawVec {
	area := int64(1) << (32 - z)
	clipBuffer := buffer * area / 256

	minX := -clipBuffer
	minY := -clipBuffer
	maxX := area + clipBuffer
	maxY := area + clipBuffer

	return ClipPolygon(geom, minX, minY, maxX, maxY)
}
