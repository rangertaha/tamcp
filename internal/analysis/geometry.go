package analysis

import "math"

type point [3]float64

// p reads a point, not ok unless it has three numbers.
func p(v []float64) (out point, ok bool) {
	return point(append(append([]float64{}, v...), 0, 0, 0)[:3]), len(v) == 3
}

func all(v ...[]float64) ([]point, bool) {
	out := make([]point, len(v))
	for i, x := range v {
		var ok bool
		if out[i], ok = p(x); !ok {
			return nil, false
		}
	}
	return out, true
}

func points(m [][]float64) [][]float64 {
	if m = complete(m); len(m) == 0 || len(m[0]) != 3 {
		return nil
	}
	return m
}

func minus(a, b point) point { return point{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b point) point {
	return point{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func out(x ...float64) any {
	if !allFinite(x) {
		return nil
	}
	return x
}

// terms of z = c0 + c1 x + c2 y + c3 x^2 + c4 x y + c5 y^2
func terms(x, y float64) []float64 { return []float64{1, x, y, x * x, x * y, y * y} }

// slopes are the derivatives of the fitted surface by x, y, xx, xy and yy.
func slopes(a args) []float64 {
	c, x, y := a.vec(0), a.num(1), a.num(2)
	if len(c) != 6 {
		return nil
	}
	return []float64{c[1] + 2*c[3]*x + c[4]*y, c[2] + c[4]*x + 2*c[5]*y, 2 * c[3], c[4], 2 * c[5]}
}

// on runs g with vector arguments, which must be points.
func on(n int, g func(a args, v []point) any) func(a args) any {
	return func(a args) any {
		list := make([][]float64, n)
		for i := range list {
			list[i] = a.vec(i)
		}
		v, ok := all(list...)
		if !ok {
			return nil
		}
		return g(a, v)
	}
}

func init() {
	add("3d",
		f("cross_product(a[], b[])", "Vector perpendicular to both", on(2, func(_ args, v []point) any {
			c := cross(v[0], v[1])
			return out(c[:]...)
		})),
		f("triple_product(a[], b[], c[])", "a . (b x c), the signed volume of the box", on(3, func(_ args, v []point) any {
			c := cross(v[1], v[2])
			return dot(v[0][:], c[:])
		})),
		f("rotate_3d(v[], axis[], angle)", "Rotate around an axis by an angle in radians", on(2, func(a args, v []point) any {
			sin, cos := math.Sincos(a.num(2))
			k, n := v[1], norm(v[1][:])
			for i := range k {
				k[i] /= n
			}
			c, d := cross(k, v[0]), dot(k[:], v[0][:])*(1-cos)
			var r point
			for i := range r {
				r[i] = v[0][i]*cos + c[i]*sin + k[i]*d
			}
			return out(r[:]...)
		})),
		f("to_spherical(v[])", "[x, y, z] to [r, polar angle, azimuth]", on(1, func(_ args, v []point) any {
			r, polar := norm(v[0][:]), 0.0
			if r > 0 {
				polar = math.Acos(min(max(v[0][2]/r, -1), 1))
			}
			return out(r, polar, math.Atan2(v[0][1], v[0][0]))
		})),
		f("from_spherical(v[])", "[r, polar angle, azimuth] to [x, y, z]", on(1, func(_ args, v []point) any {
			r := v[0][0]
			st, ct := math.Sincos(v[0][1])
			sf, cf := math.Sincos(v[0][2])
			return out(r*st*cf, r*st*sf, r*ct)
		})),
		f("to_cylindrical(v[])", "[x, y, z] to [radius, angle, z]", on(1, func(_ args, v []point) any {
			return out(math.Hypot(v[0][0], v[0][1]), math.Atan2(v[0][1], v[0][0]), v[0][2])
		})),
		f("from_cylindrical(v[])", "[radius, angle, z] to [x, y, z]", on(1, func(_ args, v []point) any {
			sin, cos := math.Sincos(v[0][1])
			return out(v[0][0]*cos, v[0][0]*sin, v[0][2])
		})),
		f("triangle_area(a[], b[], c[])", "Area of a triangle", on(3, func(_ args, v []point) any {
			c := cross(minus(v[1], v[0]), minus(v[2], v[0]))
			return norm(c[:]) / 2
		})),
		f("triangle_normal(a[], b[], c[])", "Unit normal of a triangle", on(3, func(_ args, v []point) any {
			c := cross(minus(v[1], v[0]), minus(v[2], v[0]))
			n := norm(c[:])
			return out(c[0]/n, c[1]/n, c[2]/n)
		})),
		f("tetrahedron_volume(a[], b[], c[], d[])", "Volume of a tetrahedron", on(4, func(_ args, v []point) any {
			b, c := minus(v[1], v[0]), cross(minus(v[2], v[0]), minus(v[3], v[0]))
			return math.Abs(dot(b[:], c[:])) / 6
		})),
		f("centroid(points[][])", "Mean point", func(a args) any { return vector(colMeans(complete(a.mat(0)))) }),
		f("path_length(points[][])", "Length of the path through the points", func(a args) any {
			m, s := complete(a.mat(0)), 0.0
			for i := 1; i < len(m); i++ {
				s += math.Sqrt(squared(m[i], m[i-1]))
			}
			return s
		}),
		f("plane_fit(points[][])", "Best plane [a, b, c, d]: a x + b y + c z = d, with a unit normal", func(a args) any {
			m := points(a.mat(0))
			if len(m) < 3 {
				return nil
			}
			_, v, ok := eigen(cov(m))
			if !ok {
				return nil
			}
			return append(v[2], dot(v[2], colMeans(m)))
		}),
		f("plane_distance(point[], plane[])", "Signed distance of a point to a plane from plane_fit", func(a args) any {
			q, l := a.vec(0), a.vec(1)
			if len(q) != 3 || len(l) != 4 {
				return nil
			}
			return (dot(q, l) - l[3]) / norm(l[:3])
		}),
		f("line_distance(point[], a[], b[])", "Distance of a point to the line through a and b", on(3, func(_ args, v []point) any {
			c, l := cross(minus(v[0], v[1]), minus(v[0], v[2])), minus(v[2], v[1])
			return norm(c[:]) / norm(l[:])
		})),
		f("surface_fit(points[][])", "Quadratic surface z = f(x, y) by least squares. Pass the result to surface_z, surface_gradient and surface_curvature", func(a args) any {
			m := points(a.mat(0))
			if len(m) < 6 {
				return nil
			}
			x, z := make([][]float64, len(m)), make([]float64, len(m))
			for i, r := range m {
				x[i], z[i] = terms(r[0], r[1]), r[2]
			}
			return vector(LeastSquares(x, z))
		}),
		f("surface_z(surface[], x, y)", "Height of the fitted surface", func(a args) any {
			if len(a.vec(0)) != 6 {
				return nil
			}
			return dot(a.vec(0), terms(a.num(1), a.num(2)))
		}),
		f("surface_gradient(surface[], x, y)", "[dz/dx, dz/dy]", func(a args) any {
			s := slopes(a)
			if s == nil {
				return nil
			}
			return s[:2]
		}),
		f("surface_curvature(surface[], x, y)", "[Gaussian, mean] curvature", func(a args) any {
			s := slopes(a)
			if s == nil {
				return nil
			}
			x, y, xx, xy, yy := s[0], s[1], s[2], s[3], s[4]
			w := 1 + x*x + y*y
			return []float64{(xx*yy - xy*xy) / (w * w), ((1+x*x)*yy - 2*x*y*xy + (1+y*y)*xx) / (2 * math.Pow(w, 1.5))}
		}),
		f("interpolate_3d(points[][], x, y, power=2)", "z at (x, y) by inverse-distance weighting", func(a args) any {
			s, w := 0.0, 0.0
			for _, r := range points(a.mat(0)) {
				d := math.Hypot(r[0]-a.num(1), r[1]-a.num(2))
				if d < 1e-12 {
					return r[2]
				}
				k := math.Pow(d, -a.num(3))
				s += k * r[2]
				w += k
			}
			return s / w
		}),
	)
}

// squared is the squared distance.
func squared(a, b []float64) (s float64) {
	for i := range a {
		s += (a[i] - b[i]) * (a[i] - b[i])
	}
	return s
}
