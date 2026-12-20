package tui

import (
	"fmt"
	"math"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/human"
)

// What the pages' tables are made of.

// scaled says how long the bars of a column are: the longest is the most
// there is, or the least that counts as much, so an idle server's bars
// aren't all full.
func scaled(least float64, values ...float64) func(float64) float64 {
	for _, v := range values {
		least = max(least, v)
	}
	return func(v float64) float64 {
		if least <= 0 {
			return 0
		}
		return design.Clamp(v / least)
	}
}

// cpuFloor is the CPU that fills a bar when nothing uses more, and
// memFloor the memory and netFloor the bytes a second; siteFloor is the
// milliseconds an answer takes.
const (
	cpuFloor  = 3
	memFloor  = 64 << 20
	netFloor  = 10 << 10
	siteFloor = 250
)

func cpuAmount(v float64, part func(float64) float64) *design.Amount {
	v = math.Round(v*10) / 10 // what says 0.0% has no line either
	return &design.Amount{Kind: design.CPU, Value: fmt.Sprintf("%.1f%%", v), Part: part(v)}
}

func memAmount(v uint64, part func(float64) float64) *design.Amount {
	return &design.Amount{Kind: design.Memory, Value: human.Bytes(v), Part: part(float64(v))}
}

func diskAmount(v uint64, part float64) *design.Amount {
	return &design.Amount{Kind: design.Disk, Value: human.Bytes(v), Part: part}
}

// adding is a row that adds or starts something.
func adding(id, name string) design.Line { return design.Line{ID: id, Name: name, Add: true} }

// locked is the table of a page that can't be read without admin access.
func locked(title, why string) []design.Table {
	return []design.Table{{Title: title, Note: "locked", Rows: []design.Line{{ID: "admin", Name: "Unlock admin access", Text: why}}}}
}
