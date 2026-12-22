package design

// A card has the readings of its charts over it, beside each other in equal
// parts of its width. How they look is the design's; where they are is the
// same in all of them.

// Beside is where the i-th of n things that share w columns starts, and how
// wide it is.
func Beside(i, n, w int) (x, wide int) {
	x = i * w / n
	return x, (i+1)*w/n - x
}

// Margin is what's free on both sides of what details say, and so on the
// left of each reading over them.
func (p *Pen) Margin() int {
	if p.Phone {
		return 2
	}
	return popupPad
}

// Reading is what a chart says now, in big digits, in a field of h rows that
// has its name in the second. One that's too long for those is in small ones.
func (p *Pen) Reading(x, y, w, h int, c *Chart, ink RGB) {
	x, w = x+p.Margin(), w-p.Margin()-1
	y += 2
	if h >= 7 {
		y++
	}
	if BigWidth(c.Figure)+Width(c.Unit) > w {
		p.Text(x, y+1, Fit(c.Figure+c.Unit, w), ink, true)
		return
	}
	p.Text(p.Big(x, y, c.Figure, ink), y, c.Unit, ink, true)
}
