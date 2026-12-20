package design

import (
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
)

func BenchmarkPainterChanges(b *testing.B) {
	const w, h = 200, 60
	a := NewCanvas(w, h, Hex("#10141c"))
	c := NewCanvas(w, h, Hex("#10141c"))
	vals := make([]float64, w)
	for i := range vals {
		vals[i] = float64(i%100) / 100
	}
	a.Area(2, 2, w-4, 12, vals, func(at, top float64, was RGB, col int) RGB { return Mix(Hex("#2f6be0"), Hex("#80c0ff"), at) })
	c.Area(2, 2, w-4, 12, vals, func(at, top float64, was RGB, col int) RGB { return Mix(Hex("#2f6be0"), Hex("#80c0ff"), at) })
	for y := 16; y < h-2; y++ {
		a.Text(2, y, "service-name   12.3%   482M   up 14d", Hex("#e0e6f0"), false)
		c.Text(2, y, "service-name   12.3%   482M   up 14d", Hex("#e0e6f0"), false)
	}
	// Small animated change (one chart column + 3 numbers).
	c.Text(17, 16, "14.8%", Hex("#e0e6f0"), false)
	c.Text(17, 17, " 9.1%", Hex("#e0e6f0"), false)
	c.Bar(40, 16, 20, 0.42, Hex("#2f6be0"))

	p := &Painter{profile: colorprofile.TrueColor, synced: true}
	var buf []byte
	b.Run("SmallDiff", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			buf = p.changes(buf[:0], a, c)
		}
	})
	b.Run("FullFrame", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			buf = p.changes(buf[:0], nil, c)
		}
	})
}

func BenchmarkCanvasAreaAndText(b *testing.B) {
	vals := make([]float64, 196)
	for i := range vals {
		vals[i] = float64((i*7)%100) / 100
	}
	b.ReportAllocs()
	for b.Loop() {
		c := NewCanvas(200, 60, Hex("#10141c"))
		c.Area(2, 2, 196, 12, vals, func(at, top float64, was RGB, col int) RGB { return Mix(Hex("#2f6be0"), Hex("#80c0ff"), at) })
		for y := 16; y < 58; y++ {
			c.Text(2, y, "postgres-main      18.4%   1.2G   up 29d   healthy", Hex("#e0e6f0"), false)
			c.Bar(60, y, 24, 0.63, Hex("#2f6be0"))
		}
		c.done()
	}
}

func BenchmarkGlide(b *testing.B) {
	makeScreen := func(v float64, fig, rate, use string) *Screen {
		rows := make([]Line, 20)
		for i := range rows {
			rows[i] = Line{ID: "pid:" + string(rune('a'+i)), Name: "proc", Main: &Amount{Value: use, Part: v}, Also: &Amount{Value: "256M", Part: 0.4}}
		}
		vals := make([]float64, 288)
		for i := range vals {
			vals[i] = v * float64(i) / 288
		}
		return &Screen{
			Pages: []Page{{ID: "CPU", On: true}},
			Sheet: &Sheet{
				Charts: []Chart{{Kind: CPU, Figure: fig, Unit: "%", Values: vals, Now: v}},
				Tables: []Table{{Rows: rows}},
			},
		}
	}
	var g Glide
	t0 := time.Unix(1000, 0)
	g.Aim(makeScreen(0.2, "20", "1.2K/s", "5.0%"), t0, 400*time.Millisecond)
	b.Run("Aim", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			v := 0.2 + float64(i%70)/100
			s := makeScreen(v, "55", "4.5M/s", "12.4%")
			g.Aim(s, t0.Add(time.Duration(i)*time.Second), 400*time.Millisecond)
		}
	})
	s := makeScreen(0.85, "85", "4.5M/s", "19.2%")
	g.Aim(s, t0, 400*time.Millisecond)
	b.Run("Move", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			g.Move(t0.Add(time.Duration(i%350) * time.Millisecond))
		}
	})
}
