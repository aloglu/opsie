// Package all lists opsie's designs. It's the only place that names them:
// to remove one, delete its folder and the two lines about it here.
package all

import (
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/design/blocks"
	"github.com/aloglu/opsie/internal/design/horizon"
	"github.com/aloglu/opsie/internal/design/ribbon"
)

// Designs are the looks to choose from, in the order Settings lists them.
var Designs = []design.Design{
	blocks.Design{},
	ribbon.Design{},
	horizon.Design{},
}

// Named finds a design by its name.
func Named(name string) (design.Design, bool) {
	for _, d := range Designs {
		if d.Name() == name {
			return d, true
		}
	}
	return nil, false
}

// Names are what the designs are called.
func Names() []string {
	var out []string
	for _, d := range Designs {
		out = append(out, d.Name())
	}
	return out
}
