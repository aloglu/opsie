package design

import (
	"hash/fnv"
	"math"
	"slices"
	"sync"
)

// Colors for things that have none of their own, such as apps: which one a
// name gets is worked out from the name, and no two are alike.

// LCH is a color by its lightness (0 to 1), how much color there is in it
// (0 to about .3) and its hue in degrees, in OKLCH: the same steps look the
// same size all the way round. What a screen can't show loses some color.
func LCH(l, c, hue float64) RGB {
	for ; ; c -= .005 {
		sin, cos := math.Sincos(hue * math.Pi / 180)
		a, b := max(c, 0)*cos, max(c, 0)*sin
		x, y, z := l+.3963377774*a+.2158037573*b, l-.1055613458*a-.0638541728*b, l-.0894841775*a-1.2914855480*b
		x, y, z = x*x*x, y*y*y, z*z*z
		light := [3]float64{4.0767416621*x - 3.3077115913*y + .2309699292*z, -1.2684380046*x + 2.6097574011*y - .3413193965*z, -.0041960863*x - .7034186147*y + 1.7076147010*z}
		if c > 0 && (slices.Min(light[:]) < 0 || slices.Max(light[:]) > 1) {
			continue
		}
		var out RGB
		for i, v := range light {
			if v = Clamp(v); v <= .0031308 {
				v *= 12.92
			} else {
				v = 1.055*math.Pow(v, 1/2.4) - .055
			}
			out[i] = uint8(math.Round(v * 255))
		}
		return out
	}
}

// screenLight is a color channel as light, as screens have it.
var screenLight = func() (out [256]float64) {
	for i := range out {
		if f := float64(i) / 255; f <= .04045 {
			out[i] = f / 12.92
		} else {
			out[i] = math.Pow((f+.055)/1.055, 2.4)
		}
	}
	return out
}()

// light is a color's channels as light.
func (c RGB) light() [3]float64 {
	return [3]float64{screenLight[c[0]], screenLight[c[1]], screenLight[c[2]]}
}

// lab is a color in OKLab: its lightness, and how much red and yellow is in
// it, where less than 0 is green and blue.
func (c RGB) lab() [3]float64 {
	v := c.light()
	l := math.Cbrt(.4122214708*v[0] + .5363325363*v[1] + .0514459929*v[2])
	m := math.Cbrt(.2119034982*v[0] + .6806995451*v[1] + .1073969566*v[2])
	s := math.Cbrt(.0883024619*v[0] + .2817188376*v[1] + .6299787005*v[2])
	return [3]float64{.2104542553*l + .7936177850*m - .0040720468*s, 1.9779984951*l - 2.4285922050*m + .4505937099*s, .0259040371*l + .7827717662*m - .8086757660*s}
}

// Apart is how different two colors look: 0 is the same, .05 is told apart
// side by side, and black and white are 1.
func Apart(a, b RGB) float64 {
	x, y := a.lab(), b.lab()
	return math.Sqrt((x[0]-y[0])*(x[0]-y[0]) + (x[1]-y[1])*(x[1]-y[1]) + (x[2]-y[2])*(x[2]-y[2]))
}

// Contrast is how well one color reads on another, 1 to 21, as WCAG counts
// it: text needs 4.5.
func Contrast(a, b RGB) float64 {
	shine := func(c RGB) float64 {
		v := c.light()
		return .2126*v[0] + .7152*v[1] + .0722*v[2]
	}
	x, y := shine(a), shine(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

// Legible is the contrast text needs to be read with ease.
const Legible = 4.5

// Readable is a color as text on another: the color itself if it can be read
// there, or else as much darker or lighter as it takes, with as much color in
// it as there can be. So what has a color on the page keeps it on what's
// selected. A pale color that's only made darker looks gray there: dark green
// and brown have less room for color than what's a little beside them, so the
// hue may turn a little for more.
func Readable(c, back RGB) RGB {
	if Contrast(c, back) >= Legible {
		return c
	}
	key := [2]RGB{c, back}
	if out, ok := readable.Load(key); ok {
		return out.(RGB)
	}
	v := c.lab()
	much, hue := math.Hypot(v[1], v[2]), math.Atan2(v[2], v[1])*180/math.Pi
	step, turn := .01, 0.
	if InkOn(back, RGB{}, RGB{255, 255, 255}) == (RGB{}) {
		step = -step
	}
	if much > .085 { // a gray, even one with some color in it, stays one
		much = max(much, .22)
		if step < 0 {
			turn = 25
		}
	}
	best, most := c, math.Inf(-1)
	for by := -turn; by <= turn; by += 5 {
		out := c
		for l := v[0]; l > 0 && l < 1 && Contrast(out, back) < Legible+.1; {
			l += step
			out = LCH(Clamp(l), much, hue+by)
		}
		has := out.lab()
		if has := math.Hypot(has[1], has[2]) - math.Abs(by)*.0004; has > most {
			best, most = out, has
		}
	}
	readable.Store(key, best)
	return best
}

// readable are the answers so far: there are only as many as there are
// colors for text, and every frame asks for the same.
var readable sync.Map

// InkOn is the one of some colors that reads best on another.
func InkOn(back RGB, inks ...RGB) RGB {
	return slices.MaxFunc(inks, func(a, b RGB) int {
		return int(math.Copysign(1, Contrast(a, back)-Contrast(b, back)))
	})
}

// Distinct gives each name one of the colors in from. A name starts at the
// color its letters add up to, and goes on to the next until there's one
// that's well apart from those given before: so an app keeps its color as
// far as it can when others come and go. None is given twice, unless there
// are more names than colors. The last answer is kept, as every frame asks
// the same; it's not to be changed.
func Distinct(names []string, from []RGB) map[string]RGB {
	names = slices.Clone(names)
	slices.Sort(names)
	given.Lock()
	defer given.Unlock()
	if given.out == nil || !slices.Equal(given.names, names) || !slices.Equal(given.from, from) {
		given.names, given.from, given.out = names, slices.Clone(from), distinct(slices.Clone(names), from)
	}
	return given.out
}

// Color is a section's own, of those in from, if it's one of several.
func (s *Section) Color(from []RGB) (RGB, bool) {
	if s == nil {
		return RGB{}, false
	}
	c, ok := Distinct(s.All, from)[s.Name]
	return c, ok
}

var given struct {
	sync.Mutex
	names []string
	from  []RGB
	out   map[string]RGB
}

func distinct(names []string, from []RGB) map[string]RGB {
	out := map[string]RGB{}
	var taken []RGB
	for _, n := range slices.Compact(names) {
		h := fnv.New32a()
		h.Write([]byte(n))
		start := int(h.Sum32() % uint32(len(from)))
		out[n] = from[start]
	search:
		for least := .2; least > .001; least *= .8 {
			for i := range from {
				c := from[(start+i)%len(from)]
				if !slices.ContainsFunc(taken, func(t RGB) bool { return Apart(t, c) < least }) {
					out[n] = c
					break search
				}
			}
		}
		taken = append(taken, out[n])
	}
	return out
}
