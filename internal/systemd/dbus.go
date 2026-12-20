package systemd

import (
	"context"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/aloglu/opsie/internal/dbus"
)

var (
	wantUnitProps = map[string]bool{
		"Id":                   true,
		"Description":          true,
		"LoadState":            true,
		"ActiveState":          true,
		"SubState":             true,
		"UnitFileState":        true,
		"ActiveEnterTimestamp": true,
		"CanReload":            true,
		"CanStop":              true,
		"RefuseManualStop":     true,
		"FragmentPath":         true,
		"TriggeredBy":          true,
	}
	wantServiceProps = map[string]bool{
		"Result":        true,
		"MainPID":       true,
		"MemoryCurrent": true,
		"CPUUsageNSec":  true,
		"TasksCurrent":  true,
		"NRestarts":     true,
		"ControlGroup":  true,
		"Type":          true,
	}
	wantTimerProps = map[string]bool{
		"Unit":                    true,
		"NextElapseUSecRealtime":  true,
		"NextElapseUSecMonotonic": true,
		"LastTriggerUSec":         true,
	}
)

type dbusListedUnit struct {
	name, desc, load, active, sub string
	path                          dbus.ObjectPath
}

func listUnitsByPatternsDBus(ctx context.Context, states, patterns []string) ([]dbusListedUnit, error) {
	var enc dbus.Encoder
	enc.StringSlice(states)
	enc.StringSlice(patterns)
	reply, err := dbus.System().Call(ctx, dbus.CallSpec{
		Dest:      "org.freedesktop.systemd1",
		Path:      "/org/freedesktop/systemd1",
		Interface: "org.freedesktop.systemd1.Manager",
		Member:    "ListUnitsByPatterns",
		Signature: "asas",
		Body:      enc.Bytes(),
	})
	if err != nil {
		return nil, err
	}
	dec := dbus.NewDecoder(reply.Body, reply.Order)
	end, err := dec.ArrayStart(8)
	if err != nil {
		return nil, err
	}
	var out []dbusListedUnit
	for dec.Pos() < end {
		if err := dec.Align(8); err != nil {
			return nil, err
		}
		name, err := dec.String()
		if err != nil {
			return nil, err
		}
		desc, err := dec.String()
		if err != nil {
			return nil, err
		}
		load, err := dec.String()
		if err != nil {
			return nil, err
		}
		active, err := dec.String()
		if err != nil {
			return nil, err
		}
		sub, err := dec.String()
		if err != nil {
			return nil, err
		}
		if _, err := dec.String(); err != nil { // followed
			return nil, err
		}
		path, err := dec.String()
		if err != nil {
			return nil, err
		}
		if _, err := dec.Uint32(); err != nil { // job id
			return nil, err
		}
		if _, err := dec.String(); err != nil { // job type
			return nil, err
		}
		if _, err := dec.String(); err != nil { // job path
			return nil, err
		}
		out = append(out, dbusListedUnit{
			name: name, desc: desc, load: load, active: active, sub: sub, path: dbus.ObjectPath(path),
		})
	}
	return out, nil
}

// servicesDBus lists all loaded services over the system D-Bus socket using
// our delta cache and pipelined Properties.GetAll batches (zero subprocess forks).
func servicesDBus(ctx context.Context) ([]Unit, error) {
	rows, err := listUnitsByPatternsDBus(ctx, nil, []string{"*.service"})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var (
		need    []dbusListedUnit
		cached  []Unit
		present = make(map[string]struct{}, len(rows))
	)
	unitCacheMu.Lock()
	for _, r := range rows {
		if r.load != "loaded" || strings.Contains(r.name, "@.") {
			continue
		}
		present[r.name] = struct{}{}
		c, ok := unitCache[r.name]
		ttl := unitCacheInactiveTTL
		if r.active == "active" && r.sub == "running" {
			ttl = unitCacheRunningTTL
		}
		if ok && c.active == r.active && c.sub == r.sub && c.desc == r.desc && now.Sub(c.at) < ttl {
			cached = append(cached, c.unit)
		} else {
			need = append(need, r)
		}
	}
	for k := range unitCache {
		if _, ok := present[k]; !ok {
			delete(unitCache, k)
		}
	}
	unitCacheMu.Unlock()

	if len(cached) > 0 {
		if uses := Uses(cached); len(uses) > 0 {
			for i := range cached {
				if u, ok := uses[cached[i].Name]; ok {
					cached[i].CPU, cached[i].Memory, cached[i].HaveMemory = u.CPU, u.Memory, true
				}
			}
		}
	}

	var fresh []Unit
	if len(need) > 0 {
		var unitArg, svcArg dbus.Encoder
		unitArg.String("org.freedesktop.systemd1.Unit")
		svcArg.String("org.freedesktop.systemd1.Service")
		unitBody, svcBody := unitArg.Bytes(), svcArg.Bytes()

		specs := make([]dbus.CallSpec, 0, len(need)*2)
		for _, r := range need {
			specs = append(specs,
				dbus.CallSpec{
					Dest:      "org.freedesktop.systemd1",
					Path:      r.path,
					Interface: "org.freedesktop.DBus.Properties",
					Member:    "GetAll",
					Signature: "s",
					Body:      unitBody,
				},
				dbus.CallSpec{
					Dest:      "org.freedesktop.systemd1",
					Path:      r.path,
					Interface: "org.freedesktop.DBus.Properties",
					Member:    "GetAll",
					Signature: "s",
					Body:      svcBody,
				},
			)
		}
		replies, err := dbus.System().CallBatch(ctx, specs)
		if err != nil {
			return nil, err
		}
		fresh = make([]Unit, 0, len(need))
		for i, r := range need {
			uRep, sRep := replies[i*2], replies[i*2+1]
			if uRep.Err != nil || sRep.Err != nil {
				continue
			}
			up, err := dbus.NewDecoder(uRep.Body, uRep.Order).PropMap(wantUnitProps)
			if err != nil {
				continue
			}
			sp, err := dbus.NewDecoder(sRep.Body, sRep.Order).PropMap(wantServiceProps)
			if err != nil {
				continue
			}
			if strProp(up, "LoadState") != "loaded" {
				continue
			}
			u := Unit{
				Name:        strProp(up, "Id"),
				Description: strProp(up, "Description"),
				Active:      strProp(up, "ActiveState"),
				Sub:         strProp(up, "SubState"),
				FileState:   strProp(up, "UnitFileState"),
				Fragment:    strProp(up, "FragmentPath"),
				CanReload:   boolProp(up, "CanReload"),
				CanStop:     boolPropDefault(up, "CanStop", true),
				RefuseStop:  boolProp(up, "RefuseManualStop"),
				Result:      strProp(sp, "Result"),
				Group:       strProp(sp, "ControlGroup"),
				Type:        strProp(sp, "Type"),
			}
			if u.Name == "" {
				u.Name = r.name
			}
			if list, ok := up["TriggeredBy"].([]string); ok && len(list) > 0 {
				u.TriggeredBy = strings.Join(list, " ")
			}
			if ts := u64Prop(up, "ActiveEnterTimestamp"); ts > 0 {
				u.Since = time.UnixMicro(int64(ts))
			}
			u.MainPID = int(u32Prop(sp, "MainPID"))
			if mem := u64Prop(sp, "MemoryCurrent"); mem > 0 && mem < 1<<62 {
				u.Memory, u.HaveMemory = mem, true
			} else if v, ok := sp["MemoryCurrent"].(uint64); ok && v == 0 {
				u.Memory, u.HaveMemory = 0, true
			}
			if cpu := u64Prop(sp, "CPUUsageNSec"); cpu < 1<<62 {
				u.CPU = time.Duration(cpu)
			}
			if tasks := u64Prop(sp, "TasksCurrent"); tasks < 1<<31 {
				u.Tasks = int(tasks)
			}
			u.Restarts = int(u32Prop(sp, "NRestarts"))
			fresh = append(fresh, u)
		}
		unitCacheMu.Lock()
		for _, u := range fresh {
			unitCache[u.Name] = cachedUnit{
				active: u.Active,
				sub:    u.Sub,
				desc:   u.Description,
				unit:   u,
				at:     now,
			}
		}
		unitCacheMu.Unlock()
	}

	units := make([]Unit, 0, len(cached)+len(fresh))
	units = append(units, cached...)
	units = append(units, fresh...)
	sort.Slice(units, func(i, j int) bool { return units[i].Name < units[j].Name })
	return units, nil
}

// timersDBus lists all active/loaded timers over D-Bus with zero subprocess forks.
func timersDBus(ctx context.Context) ([]Timer, error) {
	rows, err := listUnitsByPatternsDBus(ctx, nil, []string{"*.timer"})
	if err != nil {
		return nil, err
	}
	var active []dbusListedUnit
	for _, r := range rows {
		if r.load == "loaded" {
			active = append(active, r)
		}
	}
	if len(active) == 0 {
		return []Timer{}, nil
	}
	var arg dbus.Encoder
	arg.String("org.freedesktop.systemd1.Timer")
	body := arg.Bytes()
	specs := make([]dbus.CallSpec, len(active))
	for i, r := range active {
		specs[i] = dbus.CallSpec{
			Dest:      "org.freedesktop.systemd1",
			Path:      r.path,
			Interface: "org.freedesktop.DBus.Properties",
			Member:    "GetAll",
			Signature: "s",
			Body:      body,
		}
	}
	replies, err := dbus.System().CallBatch(ctx, specs)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	monoUS := monotonicMicros()
	timers := make([]Timer, 0, len(active))
	for i, r := range active {
		if replies[i].Err != nil {
			continue
		}
		tp, err := dbus.NewDecoder(replies[i].Body, replies[i].Order).PropMap(wantTimerProps)
		if err != nil {
			continue
		}
		tm := Timer{Name: r.name, Activates: strProp(tp, "Unit")}
		if last := u64Prop(tp, "LastTriggerUSec"); last > 0 && last < 1<<62 {
			tm.Last = time.UnixMicro(int64(last))
		}
		var nextRT, nextMono time.Time
		if rt := u64Prop(tp, "NextElapseUSecRealtime"); rt > 0 && rt < 1<<62 {
			nextRT = time.UnixMicro(int64(rt))
		}
		if mono := u64Prop(tp, "NextElapseUSecMonotonic"); mono > 0 && mono < 1<<62 && monoUS > 0 {
			diff := int64(mono) - int64(monoUS)
			nextMono = now.Add(time.Duration(diff) * time.Microsecond)
		}
		switch {
		case !nextRT.IsZero() && !nextMono.IsZero():
			if nextRT.Before(nextMono) {
				tm.Next = nextRT
			} else {
				tm.Next = nextMono
			}
		case !nextRT.IsZero():
			tm.Next = nextRT
		case !nextMono.IsZero():
			tm.Next = nextMono
		}
		timers = append(timers, tm)
	}
	sort.SliceStable(timers, func(i, j int) bool {
		a, b := timers[i].Next, timers[j].Next
		if a.IsZero() != b.IsZero() {
			return !a.IsZero()
		}
		return a.Before(b)
	})
	return timers, nil
}

// FailedUnits lists every failed systemd unit over D-Bus without forking
// systemctl.
func FailedUnits(ctx context.Context) ([]string, error) {
	rows, err := listUnitsByPatternsDBus(ctx, []string{"failed"}, nil)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.name != "" {
			out = append(out, r.name)
		}
	}
	return out, nil
}

func monotonicMicros() uint64 {
	const clockMonotonic = 1 // Linux CLOCK_MONOTONIC
	var ts syscall.Timespec
	if _, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockMonotonic, uintptr(unsafe.Pointer(&ts)), 0); errno == 0 && ts.Sec >= 0 {
		return uint64(ts.Sec)*1_000_000 + uint64(ts.Nsec)/1_000
	}
	return 0
}

func strProp(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func boolProp(m map[string]any, k string) bool {
	b, _ := m[k].(bool)
	return b
}

func boolPropDefault(m map[string]any, k string, def bool) bool {
	if b, ok := m[k].(bool); ok {
		return b
	}
	return def
}

func u32Prop(m map[string]any, k string) uint32 {
	u, _ := m[k].(uint32)
	return u
}

func u64Prop(m map[string]any, k string) uint64 {
	u, _ := m[k].(uint64)
	return u
}
