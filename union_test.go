package geom_test

import (
	"reflect"
	"sort"
	"testing"

	"github.com/ctessum/geom"
	"github.com/ctessum/geom/encoding/geojson"
)

func unionBox(x0, y0, x1, y1 float64) geom.Path {
	return geom.Path{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}, {X: x0, Y: y0}}
}

func TestUnionDisjointGeoJSON(t *testing.T) {
	a := geom.MultiPolygon{{unionBox(0, 0, 1, 1)}}
	b := geom.MultiPolygon{{unionBox(2, 0, 3, 1)}}
	data, err := geojson.Encode(a.Union(b))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := geojson.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.(geom.MultiPolygon)
	if !ok || len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 1 {
		t.Fatalf("expected two polygons with one exterior ring each, got %s", data)
	}
}

func TestUnionRegions(t *testing.T) {
	a := geom.Polygon{unionBox(0, 0, 1, 1)}
	b := geom.Polygon{unionBox(3, 0, 2, 1)} // clockwise
	donut := geom.Polygon{unionBox(0, 0, 10, 10), unionBox(1, 1, 9, 9)}
	island := geom.Polygon{unionBox(2, 2, 8, 8), unionBox(3, 3, 7, 7)}
	far := geom.Polygon{unionBox(12, 0, 13, 1)}
	tangent := geom.Polygon{unionBox(0, 0, 4, 4), {
		{Y: 2}, {X: 2, Y: 3}, {X: 3, Y: 2}, {X: 2, Y: 1}, {Y: 2},
	}}
	concave := geom.Polygon{{
		{}, {X: 4}, {X: 4, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 4}, {Y: 4}, {},
	}}
	for _, tc := range []struct {
		name  string
		a, b  geom.Polygonal
		areas []float64
		rings int
	}{
		{"mixed winding", a, b, []float64{1, 1}, 2},
		{"bounds", a.Bounds(), b.Bounds(), []float64{1, 1}, 2},
		{"concave", concave, geom.Polygon{unionBox(2, 2, 3, 3)}, []float64{1, 7}, 2},
		{"one shell with hole", donut, geom.Polygon{unionBox(.25, .25, .75, .75)}, []float64{36}, 2},
		{"hole and separate shell", donut, far, []float64{1, 36}, 3},
		{"hole touching shell", tangent, far, []float64{1, 13}, 3},
		{"island with hole", donut, geom.MultiPolygon{island, far}, []float64{1, 20, 36}, 5},
		{"shared corner", a, geom.Polygon{unionBox(1, 1, 2, 2)}, []float64{1, 1}, 2},
		{"shared edge", a, geom.Polygon{unionBox(1, 0, 2, 1)}, []float64{2}, 1},
		{"bridge", geom.MultiPolygon{a, b}, geom.Polygon{unionBox(.5, .25, 2.5, .75)}, []float64{2.5}, 1},
		{"empty operand", geom.MultiPolygon{a, b}, geom.Polygon{}, []float64{1, 1}, 2},
		{"both empty", geom.MultiPolygon{}, geom.Polygon{}, []float64{0}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, u := range []geom.Polygonal{tc.a.Union(tc.b), tc.b.Union(tc.a)} {
				_, multi := u.(geom.MultiPolygon)
				polys := u.Polygons()
				if multi != (len(tc.areas) > 1) || len(polys) != len(tc.areas) {
					t.Fatalf("expected areas %v, got %T %v", tc.areas, u, u)
				}
				var areas []float64
				var rings int
				for _, p := range polys {
					areas = append(areas, p.Area())
					rings += len(p)
					for i, r := range p {
						if len(r) < 4 || r[0] != r[len(r)-1] {
							t.Fatalf("invalid ring: %v", r)
						}
						if i > 0 && r[0].Within(p[:1]) == geom.Outside {
							t.Fatalf("hole outside exterior ring: %v", p)
						}
					}
				}
				sort.Float64s(areas)
				if !reflect.DeepEqual(areas, tc.areas) || rings != tc.rings {
					t.Fatalf("got areas %v and %d rings, want %v and %d", areas, rings, tc.areas, tc.rings)
				}
			}
		})
	}
}

func TestUnionCentroid(t *testing.T) {
	a := geom.Polygon{unionBox(0, 0, 10, 10), unionBox(1, 1, 9, 9)}
	b := geom.Polygon{unionBox(13, 0, 12, 1)}
	got := a.Union(b).Centroid()
	want := geom.Point{X: (36*5 + 12.5) / 37, Y: (36*5 + .5) / 37}
	if !got.Similar(want, 1e-9) {
		t.Errorf("centroid = %v, want %v", got, want)
	}
}
