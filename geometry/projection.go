package geometry

import (
	"math"
)

// ProjectionType represents the coordinate reference system.
type ProjectionType int

const (
	ProjectionEPSG4326 ProjectionType = iota // WGS84 lon/lat
	ProjectionEPSG3857                       // Web Mercator
)

// Projection holds the projection configuration.
type Projection struct {
	Name  string
	Alias string
	Type  ProjectionType
}

// Projections available in tippecanoe.
var Projections = []Projection{
	{Name: "EPSG:4326", Alias: "urn:ogc:def:crs:OGC:1.3:CRS84", Type: ProjectionEPSG4326},
	{Name: "EPSG:3857", Alias: "urn:ogc:def:crs:EPSG::3857", Type: ProjectionEPSG3857},
}

// DefaultProjection is EPSG:4326.
var DefaultProjection = &Projections[0]

// LonLatToTile converts longitude/latitude to tile coordinates at the given zoom level.
// This implements the Slippy Map tile naming convention.
// http://wiki.openstreetmap.org/wiki/Slippy_map_tilenames
func LonLatToTile(lon, lat float64, zoom int) (x, y int64) {
	// Handle infinite and NaN coordinates
	if math.IsInf(lat, 0) || math.IsNaN(lat) {
		lat = 89.9
	}
	badLon := false
	if math.IsInf(lon, 0) || math.IsNaN(lon) {
		lon = 720
		badLon = true
	}

	// Clamp latitude to prevent overflow
	if lat < -89.9 {
		lat = -89.9
	}
	if lat > 89.9 {
		lat = 89.9
	}

	// Clamp longitude
	if lon < -360 && !badLon {
		lon = -360
	}
	if lon > 360 && !badLon {
		lon = 360
	}

	latRad := lat * math.Pi / 180.0
	n := int64(1) << zoom

	llx := math.Round(float64(n) * ((lon + 180.0) / 360.0))
	lly := math.Round(float64(n) * (1.0 - (math.Log(math.Tan(latRad)+1.0/math.Cos(latRad)) / math.Pi)) / 2.0)

	return int64(llx), int64(lly)
}

// TileToLonLat converts tile coordinates to longitude/latitude at the given zoom level.
// http://wiki.openstreetmap.org/wiki/Slippy_map_tilenames
func TileToLonLat(x, y int64, zoom int) (lon, lat float64) {
	n := float64(int64(1) << zoom)
	lon = 360.0*float64(x)/n - 180.0
	lat = math.Atan(math.Sinh(math.Pi*(1.0-2.0*float64(y)/n))) * 180.0 / math.Pi
	return
}

// EPSG3857ToTile converts EPSG:3857 coordinates to tile coordinates.
func EPSG3857ToTile(ix, iy float64, zoom int) (x, y int64) {
	// Handle infinite and NaN coordinates
	if math.IsInf(iy, 0) || math.IsNaN(iy) {
		iy = 40000000.0
	}
	if math.IsInf(ix, 0) || math.IsNaN(ix) {
		ix = 40000000.0
	}

	const earthRadius = 6378137.0

	x = int64(math.Round(ix*(1<<31)/earthRadius/math.Pi + float64(int64(1)<<31)))
	y = int64(math.Round(float64((1<<32)-1) - (iy*(1<<31)/earthRadius/math.Pi + float64(int64(1)<<31))))

	if zoom != 0 {
		x = int64(math.Round(float64(x) / float64(int64(1)<<(32-zoom))))
		y = int64(math.Round(float64(y) / float64(int64(1)<<(32-zoom))))
	}
	return
}

// TileToEPSG3857 converts tile coordinates to EPSG:3857 coordinates.
func TileToEPSG3857(ix, iy int64, zoom int) (ox, oy float64) {
	const earthRadius = 6378137.0

	if zoom != 0 {
		ix <<= (32 - zoom)
		iy <<= (32 - zoom)
	}

	ox = float64(ix-int64(1)<<31) * math.Pi * earthRadius / float64(int64(1)<<31)
	oy = float64((1<<32)-1-iy-int64(1)<<31) * math.Pi * earthRadius / float64(int64(1)<<31)
	return
}

// HilbertXY2D converts x,y coordinates to a Hilbert curve distance.
// https://en.wikipedia.org/wiki/Hilbert_curve
func HilbertXY2D(n uint64, x, y uint32) uint64 {
	var d uint64
	xx, yy := x, y

	for s := n / 2; s > 0; s /= 2 {
		rx := uint64(0)
		ry := uint64(0)
		if (uint64(xx) & s) != 0 {
			rx = 1
		}
		if (uint64(yy) & s) != 0 {
			ry = 1
		}

		d += s * s * ((3 * rx) ^ ry)
		hilbertRot(uint32(s), &xx, &yy, rx, ry)
	}

	return d
}

// HilbertD2XY converts a Hilbert curve distance to x,y coordinates.
func HilbertD2XY(n, d uint64) (x, y uint32) {
	x, y = 0, 0
	for s := uint64(1); s < n; s *= 2 {
		rx := 1 & (d / 2)
		ry := 1 & (d ^ rx)
		hilbertRot(uint32(s), &x, &y, rx, ry)
		x += uint32(s * rx)
		y += uint32(s * ry)
		d /= 4
	}
	return
}

func hilbertRot(n uint32, x, y *uint32, rx, ry uint64) {
	if ry == 0 {
		if rx == 1 {
			*x = n - 1 - *x
			*y = n - 1 - *y
		}
		*x, *y = *y, *x
	}
}

// EncodeHilbert encodes x,y world coordinates to a Hilbert index.
func EncodeHilbert(wx, wy uint32) uint64 {
	return HilbertXY2D(1<<32, wx, wy)
}

// DecodeHilbert decodes a Hilbert index to x,y world coordinates.
func DecodeHilbert(index uint64) (wx, wy uint32) {
	return HilbertD2XY(1<<32, index)
}

// EncodeQuadkey encodes x,y world coordinates to a quadkey index.
func EncodeQuadkey(wx, wy uint32) uint64 {
	var out uint64

	for i := 0; i < 32; i++ {
		v := uint64((wx>>(32-(i+1)))&1) << 1
		v |= uint64((wy >> (32 - (i + 1))) & 1)
		v = v << (64 - 2*(i+1))
		out |= v
	}

	return out
}

// DecodeQuadkey decodes a quadkey index to x,y world coordinates.
func DecodeQuadkey(index uint64) (wx, wy uint32) {
	// Build decode tables
	decodex := make([]uint8, 256)
	decodey := make([]uint8, 256)

	for ix := 0; ix < 256; ix++ {
		var xx, yy uint8
		for i := 0; i < 32; i++ {
			xx |= uint8(((ix >> (64 - 2*(i+1) + 1)) & 1) << (32 - (i + 1)))
			yy |= uint8(((ix >> (64 - 2*(i+1) + 0)) & 1) << (32 - (i + 1)))
		}
		decodex[ix] = xx
		decodey[ix] = yy
	}

	wx, wy = 0, 0
	for i := 0; i < 8; i++ {
		wx |= uint32(decodex[(index>>(8*i))&0xFF]) << (4 * i)
		wy |= uint32(decodey[(index>>(8*i))&0xFF]) << (4 * i)
	}
	return
}

// EncodeVertex encodes x,y world coordinates to a simple vertex index.
func EncodeVertex(wx, wy uint32) uint64 {
	return (uint64(wx) << 32) | uint64(wy)
}
