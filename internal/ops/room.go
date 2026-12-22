package ops

import (
	"fmt"
	"strings"

	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// Room says whether there's space to pull or build a project's images.
// blocked means it would almost certainly fail; warn means it might.
func Room(p priv.Preflight, build bool) (blocked, warn string) {
	const gib = 1 << 30
	free, images := human.Bytes(p.Free), human.Bytes(p.Images)
	switch {
	case p.Free < p.Images+gib:
		blocked = fmt.Sprintf("Only %s is free where Docker keeps images, and this project's images take %s; updating needs about that much again. Free some space first.", free, images)
	case p.Free < 2*p.Images+2*gib:
		warn = fmt.Sprintf("Space is tight: %s free, and this project's images take %s.", free, images)
	}
	if build && blocked == "" && p.MemAvailable > 0 {
		mem := human.Bytes(p.MemAvailable)
		switch {
		case p.MemAvailable < 512<<20:
			blocked = "Only " + mem + " of memory is available. Building would likely fail or push the server into swapping."
		case p.MemAvailable < 1536<<20:
			warn = strings.TrimSpace(warn + " Only " + mem + " of memory is available, which may not be enough to build.")
		}
	}
	return blocked, warn
}
