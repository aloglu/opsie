package history

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

// metrics.bin is a fixed-stride binary ring sidecar beside metrics.jsonl.
// When the daemon writes samples it updates both files; when the dashboard
// launches it mmaps metrics.bin and reads 7 days of history with zero JSON
// parsing. If metrics.bin is absent, stale, or concurrently modified, Read
// falls back transparently to metrics.jsonl.

const (
	ringFile       = "metrics.bin"
	ringMagic      = "OPSIERNG"
	ringVersion    = 2
	ringHeaderSize = 4096
	ringRecordSize = 128
	ringCapacity   = 13000 // > 9 days at 1 sample/min
	ringMaxMounts  = 32
	ringMountWidth = 64
	ringFileSize   = ringHeaderSize + ringCapacity*ringRecordSize

	ringFlagHasIO uint8 = 1 << 0
)

type ringHeader struct {
	version    uint32
	capacity   uint32
	count      uint64
	jsonlSize  int64
	jsonlMtime int64
	seq        uint64
	mounts     []string
}

func encodeHeader(h ringHeader) [ringHeaderSize]byte {
	var buf [ringHeaderSize]byte
	copy(buf[0:8], ringMagic)
	binary.LittleEndian.PutUint32(buf[8:12], ringVersion)
	binary.LittleEndian.PutUint32(buf[12:16], h.capacity)
	binary.LittleEndian.PutUint64(buf[16:24], h.count)
	binary.LittleEndian.PutUint64(buf[24:32], uint64(h.jsonlSize))
	binary.LittleEndian.PutUint64(buf[32:40], uint64(h.jsonlMtime))
	n := min(len(h.mounts), ringMaxMounts)
	binary.LittleEndian.PutUint16(buf[40:42], uint16(n))
	binary.LittleEndian.PutUint64(buf[48:56], h.seq)
	off := 64
	for i := range n {
		m := h.mounts[i]
		if len(m) > ringMountWidth-1 {
			m = m[:ringMountWidth-1]
		}
		buf[off] = byte(len(m))
		copy(buf[off+1:], m)
		off += ringMountWidth
	}
	// Trailing copy of seq detects torn header reads across page writes.
	binary.LittleEndian.PutUint64(buf[ringHeaderSize-8:ringHeaderSize], h.seq)
	return buf
}

func decodeHeader(buf []byte) (ringHeader, bool) {
	if len(buf) < ringHeaderSize || string(buf[0:8]) != ringMagic {
		return ringHeader{}, false
	}
	ver := binary.LittleEndian.Uint32(buf[8:12])
	capN := binary.LittleEndian.Uint32(buf[12:16])
	if ver != ringVersion || capN == 0 {
		return ringHeader{}, false
	}
	seq := binary.LittleEndian.Uint64(buf[48:56])
	seqTail := binary.LittleEndian.Uint64(buf[ringHeaderSize-8 : ringHeaderSize])
	if seq != seqTail {
		return ringHeader{}, false
	}
	nMounts := int(binary.LittleEndian.Uint16(buf[40:42]))
	if nMounts > ringMaxMounts {
		return ringHeader{}, false
	}
	mounts := make([]string, nMounts)
	off := 64
	for i := range nMounts {
		ln := int(buf[off])
		if ln > ringMountWidth-1 {
			return ringHeader{}, false
		}
		s := string(buf[off+1 : off+1+ln])
		if s == "/" {
			s = "/"
		}
		mounts[i] = s
		off += ringMountWidth
	}
	return ringHeader{
		version:    ver,
		capacity:   capN,
		count:      binary.LittleEndian.Uint64(buf[16:24]),
		jsonlSize:  int64(binary.LittleEndian.Uint64(buf[24:32])),
		jsonlMtime: int64(binary.LittleEndian.Uint64(buf[32:40])),
		seq:        seq,
		mounts:     mounts,
	}, true
}

// encodeRecord packs s losslessly (float64) into dst. Returns false if s
// cannot be represented without loss (e.g. >4 disks, long mount path, >32
// distinct mounts, or unusual IO slice length).
func encodeRecord(dst []byte, s Sample, mountIdx func(string) (uint8, bool)) bool {
	if len(s.Disks) > 4 || (len(s.IO) != 0 && len(s.IO) != 2) {
		return false
	}
	clear(dst[:ringRecordSize])
	binary.LittleEndian.PutUint64(dst[0:8], uint64(s.At.UTC().UnixNano()))
	binary.LittleEndian.PutUint64(dst[8:16], math.Float64bits(s.CPU))
	binary.LittleEndian.PutUint64(dst[16:24], math.Float64bits(s.Mem))
	binary.LittleEndian.PutUint64(dst[24:32], math.Float64bits(s.Swap))
	binary.LittleEndian.PutUint64(dst[32:40], math.Float64bits(s.Load))
	binary.LittleEndian.PutUint64(dst[40:48], math.Float64bits(s.Rx))
	binary.LittleEndian.PutUint64(dst[48:56], math.Float64bits(s.Tx))
	var flags uint8
	if len(s.IO) == 2 {
		flags |= ringFlagHasIO
		binary.LittleEndian.PutUint64(dst[56:64], math.Float64bits(s.IO[0]))
		binary.LittleEndian.PutUint64(dst[64:72], math.Float64bits(s.IO[1]))
	}
	dst[72] = flags
	// Encode up to 4 disks deterministically (root "/" first).
	var dc uint8
	if pct, ok := s.Disks["/"]; ok {
		idx, ok := mountIdx("/")
		if !ok {
			return false
		}
		dst[74+dc] = idx
		binary.LittleEndian.PutUint64(dst[80+int(dc)*8:], math.Float64bits(pct))
		dc++
	}
	if len(s.Disks) > int(dc) {
		var keys []string
		for k := range s.Disks {
			if k != "/" {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			idx, ok := mountIdx(k)
			if !ok {
				return false
			}
			dst[74+dc] = idx
			binary.LittleEndian.PutUint64(dst[80+int(dc)*8:], math.Float64bits(s.Disks[k]))
			dc++
		}
	}
	dst[73] = dc
	return true
}

func decodeRecord(src []byte, mounts []string, ioSlab *[]float64, prevDiskKey []byte, prevDisks map[string]float64) (Sample, []byte, map[string]float64) {
	s := Sample{
		At:   time.Unix(0, int64(binary.LittleEndian.Uint64(src[0:8]))).UTC(),
		CPU:  math.Float64frombits(binary.LittleEndian.Uint64(src[8:16])),
		Mem:  math.Float64frombits(binary.LittleEndian.Uint64(src[16:24])),
		Swap: math.Float64frombits(binary.LittleEndian.Uint64(src[24:32])),
		Load: math.Float64frombits(binary.LittleEndian.Uint64(src[32:40])),
		Rx:   math.Float64frombits(binary.LittleEndian.Uint64(src[40:48])),
		Tx:   math.Float64frombits(binary.LittleEndian.Uint64(src[48:56])),
	}
	if src[72]&ringFlagHasIO != 0 {
		base := len(*ioSlab)
		*ioSlab = append(*ioSlab,
			math.Float64frombits(binary.LittleEndian.Uint64(src[56:64])),
			math.Float64frombits(binary.LittleEndian.Uint64(src[64:72])),
		)
		s.IO = (*ioSlab)[base : base+2 : base+2]
	}
	if dc := int(src[73]); dc > 0 {
		key := src[73:112]
		if prevDisks != nil && bytes.Equal(key, prevDiskKey) {
			s.Disks = prevDisks
		} else {
			disks := make(map[string]float64, dc)
			for i := range min(dc, 4) {
				idx := int(src[74+i])
				if idx < len(mounts) {
					disks[mounts[idx]] = math.Float64frombits(binary.LittleEndian.Uint64(src[80+i*8:]))
				}
			}
			s.Disks = disks
			prevDiskKey, prevDisks = key, disks
		}
	}
	return s, prevDiskKey, prevDisks
}

func writeFileAtomic(dir, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// writeRing atomically writes all samples to metrics.bin tagged with the
// current metrics.jsonl size and mtime.
func writeRing(dir string, samples []Sample, jsonlSize, jsonlMtime int64) error {
	path := filepath.Join(dir, ringFile)
	var mounts []string
	mountMap := make(map[string]uint8, 4)
	mountIdx := func(m string) (uint8, bool) {
		if len(m) > ringMountWidth-1 {
			return 0, false
		}
		if idx, ok := mountMap[m]; ok {
			return idx, true
		}
		if len(mounts) >= ringMaxMounts {
			return 0, false
		}
		idx := uint8(len(mounts))
		mounts = append(mounts, m)
		mountMap[m] = idx
		return idx, true
	}
	if len(samples) > ringCapacity {
		samples = samples[len(samples)-ringCapacity:]
	}
	buf := make([]byte, ringFileSize)
	for i, s := range samples {
		off := ringHeaderSize + i*ringRecordSize
		if !encodeRecord(buf[off:off+ringRecordSize], s, mountIdx) {
			_ = os.Remove(path)
			return nil
		}
	}
	hdr := encodeHeader(ringHeader{
		capacity:   ringCapacity,
		count:      uint64(len(samples)),
		jsonlSize:  jsonlSize,
		jsonlMtime: jsonlMtime,
		seq:        1,
		mounts:     mounts,
	})
	copy(buf[:ringHeaderSize], hdr[:])
	return writeFileAtomic(dir, path, buf)
}

// appendRing appends a single sample in-place to metrics.bin with O(1)
// 128-byte pwrite when the ring matches the previous metrics.jsonl size and
// has unused capacity. If the ring is missing, stale, full, or the sample
// cannot be encoded, it rebuilds atomically from JSONL (or removes the
// sidecar so Read falls back to exact JSONL).
func appendRing(dir string, s Sample, prevJsonlSize, jsonlSize, jsonlMtime int64) {
	path := filepath.Join(dir, ringFile)
	rebuild := func() {
		if all, err := readJSONL(filepath.Join(dir, file), time.Time{}); err == nil {
			_ = writeRing(dir, all, jsonlSize, jsonlMtime)
		} else {
			_ = os.Remove(path)
		}
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		if prevJsonlSize == 0 {
			_ = writeRing(dir, []Sample{s}, jsonlSize, jsonlMtime)
		} else {
			rebuild()
		}
		return
	}
	var hdrBuf [ringHeaderSize]byte
	_, rerr := f.ReadAt(hdrBuf[:], 0)
	h, ok := decodeHeader(hdrBuf[:])
	fi, serr := f.Stat()
	// Never overwrite a stale, truncated, or full ring in-place; atomically rebuild instead.
	if rerr != nil || serr != nil || !ok || h.capacity != ringCapacity ||
		fi.Size() < int64(ringHeaderSize)+int64(h.capacity)*ringRecordSize ||
		h.jsonlSize != prevJsonlSize || h.count >= uint64(h.capacity) {
		_ = f.Close()
		rebuild()
		return
	}
	mountIdx := func(m string) (uint8, bool) {
		if len(m) > ringMountWidth-1 {
			return 0, false
		}
		for i, existing := range h.mounts {
			if existing == m {
				return uint8(i), true
			}
		}
		if len(h.mounts) >= ringMaxMounts {
			return 0, false
		}
		idx := uint8(len(h.mounts))
		h.mounts = append(h.mounts, m)
		return idx, true
	}
	var rec [ringRecordSize]byte
	if !encodeRecord(rec[:], s, mountIdx) {
		_ = f.Close()
		_ = os.Remove(path)
		return
	}
	// Because h.count < h.capacity, slot h.count is strictly past the range
	// [0, h.count) visible to concurrent readers.
	slot := h.count
	if _, err := f.WriteAt(rec[:], int64(ringHeaderSize)+int64(slot)*ringRecordSize); err != nil {
		_ = f.Close()
		return
	}
	h.count++
	h.seq++
	h.jsonlSize = jsonlSize
	h.jsonlMtime = jsonlMtime
	outHdr := encodeHeader(h)
	_, _ = f.WriteAt(outHdr[:], 0)
	_ = f.Close()
}

// readRing mmaps metrics.bin and decodes samples from since on if metrics.bin
// is fresh relative to metrics.jsonl. Returns ok=false on any mismatch or
// concurrent header modification so the caller falls back transparently to
// metrics.jsonl.
func readRing(dir string, since time.Time, jsonlInfo os.FileInfo) ([]Sample, bool) {
	path := filepath.Join(dir, ringFile)
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() < ringHeaderSize {
		return nil, false
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, false
	}
	defer syscall.Munmap(data)

	var hdr1 [ringHeaderSize]byte
	copy(hdr1[:], data[:ringHeaderSize])
	h, ok := decodeHeader(hdr1[:])
	if !ok {
		return nil, false
	}
	if int64(ringHeaderSize)+int64(h.capacity)*ringRecordSize > int64(len(data)) {
		return nil, false
	}
	if h.jsonlSize != jsonlInfo.Size() || h.jsonlMtime != jsonlInfo.ModTime().UnixNano() {
		return nil, false
	}
	if h.count > uint64(h.capacity) {
		return nil, false
	}
	n := int(h.count)
	if n == 0 {
		if !bytes.Equal(hdr1[:], data[:ringHeaderSize]) {
			return nil, false
		}
		return nil, true
	}
	recAt := func(i int) []byte {
		off := ringHeaderSize + i*ringRecordSize
		return data[off : off+ringRecordSize]
	}
	sinceNano := since.UTC().UnixNano()
	start := 0
	if !since.IsZero() {
		start = sort.Search(n, func(i int) bool {
			return int64(binary.LittleEndian.Uint64(recAt(i)[0:8])) >= sinceNano
		})
	}
	count := n - start
	out := make([]Sample, count)
	ioSlab := make([]float64, 0, count*2)
	var prevDiskKey []byte
	var prevDisks map[string]float64
	for i := range count {
		out[i], prevDiskKey, prevDisks = decodeRecord(recAt(start+i), h.mounts, &ioSlab, prevDiskKey, prevDisks)
	}
	// Verify the header was not mutated concurrently while reading.
	if !bytes.Equal(hdr1[:], data[:ringHeaderSize]) {
		return nil, false
	}
	return out, true
}
