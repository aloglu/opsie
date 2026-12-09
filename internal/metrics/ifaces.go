package metrics

import (
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Interface is one non-loopback network interface on the server.
type Interface struct {
	Name    string   `json:"name"`
	Addrs   []string `json:"addrs,omitempty"`
	Up      bool     `json:"up"`
	Virtual bool     `json:"virtual,omitempty"`
	RxBytes uint64   `json:"rx_bytes"`
	TxBytes uint64   `json:"tx_bytes"`
}

// Interfaces lists non-loopback network interfaces with their addresses and
// cumulative byte counters, physical interfaces first.
func Interfaces() []Interface {
	list, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Interface
	for _, in := range list {
		if in.Flags&net.FlagLoopback != 0 {
			continue
		}
		f := Interface{
			Name: in.Name,
			Up:   in.Flags&net.FlagUp != 0 && in.Flags&net.FlagRunning != 0,
		}
		for _, prefix := range []string{"veth", "br-", "docker", "virbr", "cni", "flannel", "cali"} {
			if strings.HasPrefix(in.Name, prefix) {
				f.Virtual = true
				break
			}
		}
		addrs, _ := in.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.IsLinkLocalUnicast() {
				continue
			}
			f.Addrs = append(f.Addrs, ip.String())
		}
		stat := func(name string) uint64 {
			data, _ := os.ReadFile(filepath.Join("/sys/class/net", in.Name, "statistics", name))
			n, _ := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
			return n
		}
		f.RxBytes, f.TxBytes = stat("rx_bytes"), stat("tx_bytes")
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return !out[i].Virtual && out[j].Virtual })
	return out
}
