package history

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// apps.bin and services.bin are compact binary sidecars beside apps.jsonl and
// services.jsonl. They intern app/service names once in the header so loading
// 24 hours of samples avoids reflection and tens of thousands of JSON string
// allocations. If a sidecar is absent, stale, or concurrently modified,
// ReadApps and ReadServices fall back transparently to JSONL.

const (
	appBinMagic     = "OPSIEAPP"
	appBinVersion   = 2
	appBinPrefixLen = 48

	appFlagCPU uint8 = 1 << 0
	appFlagMem uint8 = 1 << 1
	appFlagRx  uint8 = 1 << 2
	appFlagTx  uint8 = 1 << 3
)

func appBinPath(jsonlPath string) string {
	if base, ok := strings.CutSuffix(jsonlPath, ".jsonl"); ok {
		return base + ".bin"
	}
	return jsonlPath + ".bin"
}

func encodeAppPrefix(jsonlSize, jsonlMtime, dataEnd int64, nSamples, headerLen uint32, nNames uint16) [appBinPrefixLen]byte {
	var p [appBinPrefixLen]byte
	copy(p[0:8], appBinMagic)
	binary.LittleEndian.PutUint32(p[8:12], appBinVersion)
	binary.LittleEndian.PutUint64(p[12:20], uint64(jsonlSize))
	binary.LittleEndian.PutUint64(p[20:28], uint64(jsonlMtime))
	binary.LittleEndian.PutUint64(p[28:36], uint64(dataEnd))
	binary.LittleEndian.PutUint32(p[36:40], nSamples)
	binary.LittleEndian.PutUint32(p[40:44], headerLen)
	binary.LittleEndian.PutUint16(p[44:46], nNames)
	return p
}

func writeAppsBin(jsonlPath string, samples []AppSample, jsonlSize, jsonlMtime int64) error {
	var names []string
	nameIdx := make(map[string]uint16, 32)
	intern := func(s string) (uint16, bool) {
		if idx, ok := nameIdx[s]; ok {
			return idx, true
		}
		if len(names) >= math.MaxUint16 || len(s) > math.MaxUint16 {
			return 0, false
		}
		idx := uint16(len(names))
		names = append(names, s)
		nameIdx[s] = idx
		return idx, true
	}
	for i := range samples {
		s := &samples[i]
		for _, m := range [4]map[string]float64{s.CPU, s.Mem, s.Rx, s.Tx} {
			for k := range m {
				if _, ok := intern(k); !ok {
					return nil
				}
			}
		}
	}

	buf := make([]byte, appBinPrefixLen, appBinPrefixLen+len(names)*24+len(samples)*256)
	for _, name := range names {
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(name)))
		buf = append(buf, name...)
	}
	headerLen := uint32(len(buf))

	appendMap := func(m map[string]float64) {
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(m)))
		for k, v := range m {
			buf = binary.LittleEndian.AppendUint16(buf, nameIdx[k])
			buf = binary.LittleEndian.AppendUint64(buf, math.Float64bits(v))
		}
	}
	for i := range samples {
		s := &samples[i]
		buf = binary.LittleEndian.AppendUint64(buf, uint64(s.At.UTC().UnixNano()))
		var flags uint8
		if s.CPU != nil {
			flags |= appFlagCPU
		}
		if s.Mem != nil {
			flags |= appFlagMem
		}
		if s.Rx != nil {
			flags |= appFlagRx
		}
		if s.Tx != nil {
			flags |= appFlagTx
		}
		buf = append(buf, flags)
		if flags&appFlagCPU != 0 {
			appendMap(s.CPU)
		}
		if flags&appFlagMem != 0 {
			appendMap(s.Mem)
		}
		if flags&appFlagRx != 0 {
			appendMap(s.Rx)
		}
		if flags&appFlagTx != 0 {
			appendMap(s.Tx)
		}
	}

	prefix := encodeAppPrefix(jsonlSize, jsonlMtime, int64(len(buf)), uint32(len(samples)), headerLen, uint16(len(names)))
	copy(buf[:appBinPrefixLen], prefix[:])

	path := appBinPath(jsonlPath)
	return writeFileAtomic(filepath.Dir(path), path, buf)
}

// appendAppsBin appends one AppSample to the binary sidecar at dataEnd when
// the sidecar matches prevJsonlSize and all app/service names are already
// interned; otherwise it rebuilds the sidecar atomically from JSONL.
func appendAppsBin(jsonlPath string, s AppSample, prevJsonlSize int64) {
	info, err := os.Stat(jsonlPath)
	if err != nil {
		return
	}
	rebuild := func() {
		if all, rerr := readLines(jsonlPath, time.Time{}, func(x *AppSample) time.Time { return x.At }); rerr == nil {
			_ = writeAppsBin(jsonlPath, all, info.Size(), info.ModTime().UnixNano())
		}
	}
	path := appBinPath(jsonlPath)
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		rebuild()
		return
	}
	var pfx [appBinPrefixLen]byte
	if _, err := f.ReadAt(pfx[:], 0); err != nil || string(pfx[0:8]) != appBinMagic || binary.LittleEndian.Uint32(pfx[8:12]) != appBinVersion {
		_ = f.Close()
		rebuild()
		return
	}
	oldJsonlSize := int64(binary.LittleEndian.Uint64(pfx[12:20]))
	dataEnd := int64(binary.LittleEndian.Uint64(pfx[28:36]))
	nSamples := binary.LittleEndian.Uint32(pfx[36:40])
	headerLen := binary.LittleEndian.Uint32(pfx[40:44])
	nNames := int(binary.LittleEndian.Uint16(pfx[44:46]))

	fi, err := f.Stat()
	if err != nil || oldJsonlSize != prevJsonlSize || int64(headerLen) < appBinPrefixLen || dataEnd < int64(headerLen) || dataEnd > fi.Size() {
		_ = f.Close()
		rebuild()
		return
	}

	nameTable := make([]byte, int(headerLen)-appBinPrefixLen)
	if _, err := f.ReadAt(nameTable, appBinPrefixLen); err != nil {
		_ = f.Close()
		rebuild()
		return
	}
	pos := 0
	nameIdx := make(map[string]uint16, nNames)
	for i := range nNames {
		if pos+2 > len(nameTable) {
			_ = f.Close()
			rebuild()
			return
		}
		ln := int(binary.LittleEndian.Uint16(nameTable[pos:]))
		pos += 2
		if pos+ln > len(nameTable) {
			_ = f.Close()
			rebuild()
			return
		}
		nameIdx[string(nameTable[pos:pos+ln])] = uint16(i)
		pos += ln
	}

	// Check if all keys exist in the existing header name table.
	for _, m := range [4]map[string]float64{s.CPU, s.Mem, s.Rx, s.Tx} {
		for k := range m {
			if _, ok := nameIdx[k]; !ok {
				_ = f.Close()
				rebuild()
				return
			}
		}
	}

	var rec []byte
	rec = binary.LittleEndian.AppendUint64(rec, uint64(s.At.UTC().UnixNano()))
	var flags uint8
	if s.CPU != nil {
		flags |= appFlagCPU
	}
	if s.Mem != nil {
		flags |= appFlagMem
	}
	if s.Rx != nil {
		flags |= appFlagRx
	}
	if s.Tx != nil {
		flags |= appFlagTx
	}
	rec = append(rec, flags)
	appendMap := func(m map[string]float64) {
		rec = binary.LittleEndian.AppendUint16(rec, uint16(len(m)))
		for k, v := range m {
			rec = binary.LittleEndian.AppendUint16(rec, nameIdx[k])
			rec = binary.LittleEndian.AppendUint64(rec, math.Float64bits(v))
		}
	}
	if flags&appFlagCPU != 0 {
		appendMap(s.CPU)
	}
	if flags&appFlagMem != 0 {
		appendMap(s.Mem)
	}
	if flags&appFlagRx != 0 {
		appendMap(s.Rx)
	}
	if flags&appFlagTx != 0 {
		appendMap(s.Tx)
	}
	// Write new record strictly after dataEnd (invisible to concurrent readers),
	// then publish the new prefix in a single 48-byte write.
	if _, err := f.WriteAt(rec, dataEnd); err != nil {
		_ = f.Close()
		return
	}
	nextPfx := encodeAppPrefix(info.Size(), info.ModTime().UnixNano(), dataEnd+int64(len(rec)), nSamples+1, headerLen, uint16(nNames))
	_, _ = f.WriteAt(nextPfx[:], 0)
	_ = f.Close()
}

func readAppsBin(jsonlPath string, since time.Time, jsonlInfo os.FileInfo) ([]AppSample, bool) {
	path := appBinPath(jsonlPath)
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() < appBinPrefixLen {
		return nil, false
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, false
	}
	defer syscall.Munmap(data)

	var pfx1 [appBinPrefixLen]byte
	copy(pfx1[:], data[:appBinPrefixLen])
	if string(pfx1[0:8]) != appBinMagic || binary.LittleEndian.Uint32(pfx1[8:12]) != appBinVersion {
		return nil, false
	}
	if int64(binary.LittleEndian.Uint64(pfx1[12:20])) != jsonlInfo.Size() ||
		int64(binary.LittleEndian.Uint64(pfx1[20:28])) != jsonlInfo.ModTime().UnixNano() {
		return nil, false
	}
	dataEnd := int64(binary.LittleEndian.Uint64(pfx1[28:36]))
	nSamples := int(binary.LittleEndian.Uint32(pfx1[36:40]))
	headerLen := int(binary.LittleEndian.Uint32(pfx1[40:44]))
	nNames := int(binary.LittleEndian.Uint16(pfx1[44:46]))
	if headerLen < appBinPrefixLen || dataEnd < int64(headerLen) || dataEnd > int64(len(data)) {
		return nil, false
	}
	end := int(dataEnd)

	pos := appBinPrefixLen
	names := make([]string, nNames)
	for i := range nNames {
		if pos+2 > headerLen {
			return nil, false
		}
		ln := int(binary.LittleEndian.Uint16(data[pos:]))
		pos += 2
		if pos+ln > headerLen {
			return nil, false
		}
		names[i] = string(data[pos : pos+ln])
		pos += ln
	}
	pos = headerLen

	sinceNano := since.UTC().UnixNano()
	out := make([]AppSample, 0, nSamples)

	readMap := func(keep bool) (map[string]float64, bool) {
		if pos+2 > end {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint16(data[pos:]))
		pos += 2
		need := n * 10
		if pos+need > end {
			return nil, false
		}
		if !keep {
			pos += need
			return nil, true
		}
		m := make(map[string]float64, n)
		for range n {
			idx := int(binary.LittleEndian.Uint16(data[pos:]))
			v := math.Float64frombits(binary.LittleEndian.Uint64(data[pos+2:]))
			pos += 10
			if idx < len(names) {
				m[names[idx]] = v
			}
		}
		return m, true
	}

	for range nSamples {
		if pos+9 > end {
			return nil, false
		}
		atNano := int64(binary.LittleEndian.Uint64(data[pos:]))
		flags := data[pos+8]
		pos += 9
		keep := since.IsZero() || atNano >= sinceNano
		var s AppSample
		if keep {
			s.At = time.Unix(0, atNano).UTC()
		}
		var ok bool
		if flags&appFlagCPU != 0 {
			if s.CPU, ok = readMap(keep); !ok {
				return nil, false
			}
		}
		if flags&appFlagMem != 0 {
			if s.Mem, ok = readMap(keep); !ok {
				return nil, false
			}
		}
		if flags&appFlagRx != 0 {
			if s.Rx, ok = readMap(keep); !ok {
				return nil, false
			}
		}
		if flags&appFlagTx != 0 {
			if s.Tx, ok = readMap(keep); !ok {
				return nil, false
			}
		}
		if keep {
			out = append(out, s)
		}
	}
	// Verify the prefix was not mutated concurrently while decoding.
	if !bytes.Equal(pfx1[:], data[:appBinPrefixLen]) {
		return nil, false
	}
	return out, true
}
