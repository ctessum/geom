package geom

import (
	"math"
	"reflect"
	"sort"

	"github.com/ctessum/polyclip-go"
)

// A Path is a series of connected points.
type Path []Point

// Len returns the number of Points in the receiver.
func (p Path) Len() int {
	return len(p)
}

// XY returns the coordinates of point i.
func (p Path) XY(i int) (x, y float64) {
	return p[i].X, p[i].Y
}

// A Polygon is a series of closed rings. The inner rings should be nested
// inside of the outer ring.
type Polygon []Path

// Bounds gives the rectangular extents of the polygon.
func (p Polygon) Bounds() *Bounds {
	b := NewBounds()
	b.extendPointss(p)
	return b
}

// Polygons returns []{p} to fulfill the Polygonal interface.
func (p Polygon) Polygons() []Polygon {
	return []Polygon{p}
}

// Intersection returns the area(s) shared by p and p2.
func (p Polygon) Intersection(p2 Polygonal) Polygonal {
	return p.op(p2, polyclip.INTERSECTION)
}

// Union returns the combination of p and p2.
func (p Polygon) Union(p2 Polygonal) Polygonal {
	return groupUnionRings(p.op(p2, polyclip.UNION))
}

// XOr returns the area(s) occupied by either p or p2 but not both.
func (p Polygon) XOr(p2 Polygonal) Polygonal {
	return p.op(p2, polyclip.XOR)
}

// Difference subtracts p2 from p.
func (p Polygon) Difference(p2 Polygonal) Polygonal {
	return p.op(p2, polyclip.DIFFERENCE)
}

func (p Polygon) op(p2 Polygonal, op polyclip.Op) Polygon {
	pp := p.toPolyClip()
	var pp2 polyclip.Polygon
	for _, pp2x := range p2.Polygons() {
		pp2 = append(pp2, pp2x.toPolyClip()...)
	}
	return polyClipToPolygon(pp.Construct(op, pp2))
}

func (p Polygon) toPolyClip() polyclip.Polygon {
	o := make(polyclip.Polygon, len(p))
	for i, r := range p {
		o[i] = make(polyclip.Contour, len(r))
		for j, pp := range r {
			o[i][j] = polyclip.Point(pp)
		}
	}
	return o
}

func polyClipToPolygon(p polyclip.Polygon) Polygon {
	pp := make(Polygon, len(p))
	for i, r := range p {
		pp[i] = make([]Point, len(r)+1)
		for j, ppp := range r {
			pp[i][j] = Point(ppp)
		}
		// Close the ring as per OGC standard.
		pp[i][len(r)] = pp[i][0]
	}
	return pp
}

// groupUnionRings separates the non-crossing contours returned by polyclip.
// Winding alone cannot distinguish holes from disjoint exterior rings.
func groupUnionRings(rings Polygon) Polygonal {
	if len(rings) < 2 {
		return rings
	}

	// Sweep along the longer axis. A containing ring always starts first,
	// or has greater area if the two bounds start at the same position.
	type ring struct {
		index    int
		owner    int // Index into the result for a hole, -1 for an exterior.
		min, max float64
		area     float64
	}
	bounds := rings.ringBounds()
	extent := NewBounds()
	for _, b := range bounds {
		extent.Extend(b)
	}
	vertical := extent.Max.Y-extent.Min.Y > extent.Max.X-extent.Min.X
	order := make([]ring, len(rings))
	for i, b := range bounds {
		min, max := b.Min.X, b.Max.X
		if vertical {
			min, max = b.Min.Y, b.Max.Y
		}
		order[i] = ring{i, -1, min, max, signedarea(rings[i])}
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].min != order[j].min {
			return order[i].min < order[j].min
		}
		return math.Abs(order[i].area) > math.Abs(order[j].area)
	})

	var result MultiPolygon
	for i, r := range order {
		path, box := rings[r.index], bounds[r.index]
		// A shell owns its holes. A ring inside a hole starts a new
		// polygon, so the innermost container determines membership.
		owner := -1
		if r.owner < 0 {
			owner = len(result)
			result = append(result, Polygon{path})
		} else {
			result[r.owner] = append(result[r.owner], path)
		}
		for j := i + 1; j < len(order) && order[j].min <= r.max; j++ {
			k := order[j].index
			if bounds[k].Within(box) != Outside && unionRingInside(rings[k], path, box) {
				order[j].owner = owner
			}
		}
	}
	if len(result) == 1 {
		return result[0]
	}

	// MultiPolygon.Centroid needs counterclockwise exteriors and clockwise
	// holes. Only reverse coordinates copied by polyClipToPolygon.
	for _, r := range order {
		clockwise, hole := r.area < 0, r.owner >= 0
		if clockwise != hole {
			path := rings[r.index]
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
		}
	}
	return result
}

func unionRingInside(inner, outer Path, box *Bounds) bool {
	polygon, bounds := Polygon{outer}, []*Bounds{box}
	// Contours may touch. If every vertex lies on the boundary, try
	// edge midpoints to distinguish an inscribed ring from a neighbor.
	for _, pt := range inner {
		if in := pointInPolygon(pt, polygon, bounds); in != OnEdge {
			return in == Inside
		}
	}
	for i, pt := range inner[1:] {
		mid := Point{(inner[i].X + pt.X) / 2, (inner[i].Y + pt.Y) / 2}
		if in := pointInPolygon(mid, polygon, bounds); in != OnEdge {
			return in == Inside
		}
	}
	return false
}

// Len returns the number of points in the receiver.
func (p Polygon) Len() int {
	var i int
	for _, r := range p {
		i += len(r)
	}
	return i
}

// Points returns an iterator for the points in the receiver.
func (p Polygon) Points() func() Point {
	var i, j int
	return func() Point {
		if i == len(p[j]) {
			j++
			i = 0
		}
		i++
		return p[j][i-1]
	}
}

// Within calculates whether p is within poly.
func (p Polygon) Within(poly Polygonal) WithinStatus {
	if reflect.DeepEqual(p, poly) {
		return OnEdge
	}
	for _, r := range p {
		for _, pt := range r {
			if pointInPolygonal(pt, poly) == Outside {
				return Outside
			}
		}
	}
	return Inside
}
