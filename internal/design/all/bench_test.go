package all

import (
	"testing"

	"github.com/aloglu/opsie/internal/design"
)

func BenchmarkCompose200x60(b *testing.B) {
	s := sample()
	for _, d := range Designs {
		b.Run(d.Name(), func(b *testing.B) {
			b.ReportAllocs()
			var targets []design.Target
			for b.Loop() {
				out := design.Compose(d, 200, 60, s, design.View{Targets: targets})
				targets = out.Targets[:0]
				out.Screen.Done()
			}
		})
	}
}
