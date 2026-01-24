package geometry

import (
	"container/heap"
	"math"
)

// DouglasPeucker simplifies a line or polygon ring using the Douglas-Peucker algorithm.
// It marks points that should be retained by setting their Necessary flag.
// epsilon is the maximum perpendicular distance allowed.
// retain is the minimum number of points to keep.
func DouglasPeucker(geom DrawVec, start, n int, epsilon float64, kept, retain int) {
	if n < 2 {
		return
	}

	// Use a stack-based iterative approach instead of recursion
	type segment struct {
		first, second int
	}

	stack := make([]segment, 0, 32)

	// Find all pre-marked necessary points and push segments
	prev := 0
	for here := 1; here < n; here++ {
		if geom[start+here].Necessary != 0 {
			stack = append(stack, segment{prev, here})
			prev = here
		}
	}

	// Process segments
	for len(stack) > 0 {
		// Pop
		seg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		first := seg.first
		second := seg.second

		var maxDist float64 = -1
		var farthestIdx int

		// Find the point with maximum distance
		if geom[start+first].Less(geom[start+second]) {
			farthestIdx = first
			for i := first + 1; i < second; i++ {
				dist := DistanceFromLine(
					geom[start+i].X, geom[start+i].Y,
					geom[start+first].X, geom[start+first].Y,
					geom[start+second].X, geom[start+second].Y,
				)

				if (dist > epsilon || kept < retain) &&
					(dist > maxDist || (dist == maxDist && geom[start+i].Less(geom[start+farthestIdx]))) {
					farthestIdx = i
					maxDist = dist
				}
			}
		} else {
			farthestIdx = second
			for i := second - 1; i > first; i-- {
				dist := DistanceFromLine(
					geom[start+i].X, geom[start+i].Y,
					geom[start+second].X, geom[start+second].Y,
					geom[start+first].X, geom[start+first].Y,
				)

				if (dist > epsilon || kept < retain) &&
					(dist > maxDist || (dist == maxDist && geom[start+i].Less(geom[start+farthestIdx]))) {
					farthestIdx = i
					maxDist = dist
				}
			}
		}

		if maxDist >= 0 {
			// Mark the farthest point as necessary
			geom[start+farthestIdx].Necessary = 1
			kept++

			// Push new segments to process
			if geom[start+first].Less(geom[start+second]) {
				if farthestIdx-first > 1 {
					stack = append(stack, segment{first, farthestIdx})
				}
				if second-farthestIdx > 1 {
					stack = append(stack, segment{farthestIdx, second})
				}
			} else {
				if second-farthestIdx > 1 {
					stack = append(stack, segment{farthestIdx, second})
				}
				if farthestIdx-first > 1 {
					stack = append(stack, segment{first, farthestIdx})
				}
			}
		}
	}
}

// visItem represents an item in the Visvalingam min-heap.
type visItem struct {
	area       float64  // triangle area
	pointIndex int      // index in original geometry
	heapIndex  int      // index in heap for updates
	next       *visItem // linked list next
	prev       *visItem // linked list prev
}

// visHeap implements heap.Interface for visvalingam algorithm
type visHeap []*visItem

func (h visHeap) Len() int           { return len(h) }
func (h visHeap) Less(i, j int) bool { return h[i].area < h[j].area }
func (h visHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIndex = i
	h[j].heapIndex = j
}

func (h *visHeap) Push(x any) {
	item := x.(*visItem)
	item.heapIndex = len(*h)
	*h = append(*h, item)
}

func (h *visHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.heapIndex = -1
	*h = old[0 : n-1]
	return item
}

// doubleTriangleArea calculates 2x the area of the triangle formed by three points.
func doubleTriangleArea(geom DrawVec, start, i1, i2, i3 int) float64 {
	a := geom[start+i1]
	b := geom[start+i2]
	c := geom[start+i3]

	return math.Abs(float64((b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)))
}

// Visvalingam simplifies a line or polygon ring using the Visvalingam-Whyatt algorithm.
// It marks points that should be retained by setting their Necessary flag.
// threshold is the minimum triangle area to retain.
// retain is the minimum number of points to keep.
func Visvalingam(geom DrawVec, start, end int, threshold float64, retain int) {
	n := end - start
	if n < 3 {
		// Mark all points as necessary
		for i := start; i < end; i++ {
			geom[i].Necessary = 1
		}
		return
	}

	// Double the threshold since we use double triangle area
	threshold *= 2

	// Create linked list items
	items := make([]visItem, n)

	// Initialize the linked list and heap
	h := make(visHeap, 0, n)

	// First point
	items[0].area = math.Inf(1)
	items[0].pointIndex = 0
	heap.Push(&h, &items[0])

	// Middle points
	for i := 1; i < n-1; i++ {
		items[i].area = doubleTriangleArea(geom, start, i-1, i, i+1)
		items[i].pointIndex = i
		items[i].prev = &items[i-1]
		items[i-1].next = &items[i]
		heap.Push(&h, &items[i])
	}

	// Last point
	items[n-1].area = math.Inf(1)
	items[n-1].pointIndex = n - 1
	items[n-1].prev = &items[n-2]
	items[n-2].next = &items[n-1]
	heap.Push(&h, &items[n-1])

	// Process the heap
	removed := 0
	for h.Len() > 0 {
		current := heap.Pop(&h).(*visItem)

		// Stop if area exceeds threshold or we've removed enough
		if current.area > threshold || n-removed <= retain {
			// Put it back and stop
			heap.Push(&h, current)
			break
		}

		// Remove from linked list
		if current.prev != nil {
			current.prev.next = current.next
		}
		if current.next != nil {
			current.next.prev = current.prev
		}
		removed++

		// Update neighbor areas
		if current.prev != nil && current.prev.prev != nil && current.next != nil {
			newArea := doubleTriangleArea(geom, start,
				current.prev.prev.pointIndex,
				current.prev.pointIndex,
				current.next.pointIndex)
			// Ensure area doesn't decrease (Visvalingam property)
			newArea = math.Max(newArea, current.area)
			current.prev.area = newArea
			heap.Fix(&h, current.prev.heapIndex)
		}

		if current.next != nil && current.next.next != nil && current.prev != nil {
			newArea := doubleTriangleArea(geom, start,
				current.prev.pointIndex,
				current.next.pointIndex,
				current.next.next.pointIndex)
			// Ensure area doesn't decrease (Visvalingam property)
			newArea = math.Max(newArea, current.area)
			current.next.area = newArea
			heap.Fix(&h, current.next.heapIndex)
		}
	}

	// Mark remaining points as necessary
	item := &items[0]
	for item != nil {
		geom[start+item.pointIndex].Necessary = 1
		item = item.next
	}
}

// SimplifyLines simplifies line geometries using the specified algorithm.
// detail is the tile detail level.
// simplification is the simplification factor.
// useVisvalingam selects Visvalingam algorithm if true, Douglas-Peucker if false.
func SimplifyLines(geom DrawVec, z, detail int, simplification float64, useVisvalingam bool, retain int) DrawVec {
	if len(geom) == 0 || simplification <= 0 {
		return geom
	}

	res := float64(int64(1) << (32 - detail - z))

	// Mark moveto and closepath as necessary, lineto as not necessary
	for i := range geom {
		switch geom[i].Op {
		case OpMoveTo:
			geom[i].Necessary = 1
		case OpLineTo:
			geom[i].Necessary = 0
		default:
			geom[i].Necessary = 1
		}
	}

	// Process each ring/line segment
	for i := 0; i < len(geom); i++ {
		if geom[i].Op == OpMoveTo {
			j := i + 1
			for j < len(geom) && geom[j].Op == OpLineTo {
				j++
			}

			// Mark endpoints as necessary
			geom[i].Necessary = 1
			if j > i {
				geom[j-1].Necessary = 1
			}

			if j-i > 1 {
				if useVisvalingam {
					// Empirical mapping from Douglas-Peucker to Visvalingam
					sim := simplification * (0.1596*float64(z) + 0.878)
					scale := (res * sim) * (res * sim)
					scale = math.Exp(1.002*math.Log(scale) + 0.3043)
					Visvalingam(geom, i, j, scale, retain)
				} else {
					DouglasPeucker(geom, i, j-i, res*simplification, 2, retain)
				}
			}

			i = j - 1
		}
	}

	// Filter to only necessary points
	out := make(DrawVec, 0, len(geom))
	for i := range geom {
		if geom[i].Necessary != 0 {
			out = append(out, geom[i])
		}
	}

	return out
}

// SimplifyPolygon simplifies polygon geometries.
// Ensures at least 4 points are retained per ring for valid polygons.
func SimplifyPolygon(geom DrawVec, z, detail int, simplification float64, useVisvalingam bool) DrawVec {
	// Polygons need at least 4 points per ring (including closing point)
	return SimplifyLines(geom, z, detail, simplification, useVisvalingam, 4)
}
