// Package dbus is a minimal, zero-dependency D-Bus wire client over Linux's
// system bus socket (/run/dbus/system_bus_socket). It replaces repeated
// systemctl, loginctl, and timedatectl subprocess forks with direct socket
// calls (including pipelined batches).
package dbus

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const SystemSocket = "/run/dbus/system_bus_socket"

const (
	msgMethodCall   byte = 1
	msgMethodReturn byte = 2
	msgError        byte = 3
	msgSignal       byte = 4
)

const (
	hdrPath        byte = 1
	hdrInterface   byte = 2
	hdrMember      byte = 3
	hdrErrorName   byte = 4
	hdrReplySerial byte = 5
	hdrDestination byte = 6
	hdrSender      byte = 7
	hdrSignature   byte = 8
)

// ObjectPath distinguishes D-Bus object paths ('o') from strings ('s').
type ObjectPath string

// Message is one D-Bus method call for Call or CallBatch.
type CallSpec struct {
	Dest      string
	Path      ObjectPath
	Interface string
	Member    string
	Signature string
	Body      []byte
}

// Reply is the decoded raw reply for a CallSpec.
type Reply struct {
	Body      []byte
	Signature string
	Order     binary.ByteOrder
	Err       error
}

// Conn is a persistent connection to a D-Bus daemon. Safe for concurrent use
// (calls serialize on mu, and CallBatch pipelines multiple requests in one
// write/read burst).
type Conn struct {
	mu     sync.Mutex
	addr   string
	nc     net.Conn
	r      *bufio.Reader
	serial uint32
}

var (
	sysOnce sync.Once
	sysConn *Conn
)

// System returns the shared system-bus client.
func System() *Conn {
	sysOnce.Do(func() {
		sysConn = &Conn{addr: SystemSocket}
	})
	return sysConn
}

func (c *Conn) ensureLocked(ctx context.Context) error {
	if c.nc != nil {
		return nil
	}
	var d net.Dialer
	nc, err := d.DialContext(ctx, "unix", c.addr)
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = nc.SetDeadline(dl)
	} else {
		_ = nc.SetDeadline(time.Now().Add(5 * time.Second))
	}
	if err := handshake(nc); err != nil {
		_ = nc.Close()
		return err
	}
	c.nc = nc
	c.r = bufio.NewReaderSize(nc, 64<<10)
	c.serial = 0
	// Mandatory Hello call on every D-Bus connection.
	replies, err := c.batchLocked(ctx, []CallSpec{{
		Dest:      "org.freedesktop.DBus",
		Path:      "/org/freedesktop/DBus",
		Interface: "org.freedesktop.DBus",
		Member:    "Hello",
	}})
	if err != nil || len(replies) != 1 || replies[0].Err != nil {
		c.resetLocked()
		if err != nil {
			return err
		}
		if len(replies) == 1 && replies[0].Err != nil {
			return replies[0].Err
		}
		return errors.New("dbus: Hello failed")
	}
	return nil
}

func (c *Conn) resetLocked() {
	if c.nc != nil {
		_ = c.nc.Close()
		c.nc = nil
		c.r = nil
	}
}

func handshake(nc net.Conn) error {
	uidHex := hex.EncodeToString([]byte(strconv.Itoa(os.Geteuid())))
	if _, err := nc.Write([]byte("\x00AUTH EXTERNAL " + uidHex + "\r\n")); err != nil {
		return err
	}
	r := bufio.NewReader(nc)
	line, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "OK ") {
		return fmt.Errorf("dbus: auth rejected: %q", strings.TrimSpace(line))
	}
	_, err = nc.Write([]byte("BEGIN\r\n"))
	return err
}

// Call sends a single D-Bus method call and waits for its reply.
func (c *Conn) Call(ctx context.Context, spec CallSpec) (Reply, error) {
	replies, err := c.CallBatch(ctx, []CallSpec{spec})
	if err != nil {
		return Reply{}, err
	}
	if replies[0].Err != nil {
		return replies[0], replies[0].Err
	}
	return replies[0], nil
}

// maxBatchInFlight keeps pipelined bursts well under dbus-daemon's default
// max_replies_per_connection limit (128).
const maxBatchInFlight = 32

// CallBatch pipelines specs in chunks and collects every reply,
// retrying once if a stale cached connection was closed by the daemon.
func (c *Conn) CallBatch(ctx context.Context, specs []CallSpec) ([]Reply, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Reply, len(specs))
	for from := 0; from < len(specs); from += maxBatchInFlight {
		to := min(from+maxBatchInFlight, len(specs))
		chunk := specs[from:to]
		var (
			replies []Reply
			err     error
		)
		for attempt := range 2 {
			if err = c.ensureLocked(ctx); err != nil {
				return nil, err
			}
			replies, err = c.batchLocked(ctx, chunk)
			if err == nil {
				break
			}
			c.resetLocked()
			if attempt == 1 || ctx.Err() != nil {
				return nil, err
			}
		}
		copy(out[from:to], replies)
	}
	return out, nil
}

func (c *Conn) batchLocked(ctx context.Context, specs []CallSpec) ([]Reply, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	nc := c.nc
	if dl, ok := ctx.Deadline(); ok {
		_ = nc.SetDeadline(dl)
	} else {
		_ = nc.SetDeadline(time.Now().Add(10 * time.Second))
	}
	stopCancel := context.AfterFunc(ctx, func() {
		_ = nc.SetDeadline(time.Now())
	})
	defer func() {
		stopCancel()
		if c.nc != nil {
			_ = c.nc.SetDeadline(time.Time{})
		}
	}()

	want := make(map[uint32]int, len(specs))
	var wire []byte
	for i, spec := range specs {
		c.serial++
		if c.serial == 0 {
			c.serial = 1
		}
		want[c.serial] = i
		wire = appendMessage(wire, c.serial, spec)
	}
	if _, err := c.nc.Write(wire); err != nil {
		return nil, err
	}

	replies := make([]Reply, len(specs))
	remaining := len(specs)
	for remaining > 0 {
		msgType, order, sig, replySerial, errName, body, err := readMessage(c.r)
		if err != nil {
			return nil, err
		}
		if msgType == msgSignal {
			continue
		}
		idx, ok := want[replySerial]
		if !ok {
			continue
		}
		delete(want, replySerial)
		remaining--
		if msgType == msgError {
			errMsg := errName
			if sig != "" && sig[0] == 's' && len(body) > 0 {
				dec := NewDecoder(body, order)
				if s, derr := dec.String(); derr == nil && s != "" {
					errMsg = errName + ": " + s
				}
			}
			replies[idx] = Reply{Err: errors.New(errMsg)}
		} else {
			replies[idx] = Reply{Body: body, Signature: sig, Order: order}
		}
	}
	return replies, nil
}

// --- wire encoding ---

// Encoder writes little-endian D-Bus values.
type Encoder struct {
	buf []byte
}

func (e *Encoder) Bytes() []byte { return e.buf }

func (e *Encoder) pad(align int) {
	for len(e.buf)%align != 0 {
		e.buf = append(e.buf, 0)
	}
}

func (e *Encoder) Byte(v byte) { e.buf = append(e.buf, v) }

func (e *Encoder) Uint32(v uint32) {
	e.pad(4)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, v)
}

func (e *Encoder) String(s string) {
	e.Uint32(uint32(len(s)))
	e.buf = append(e.buf, s...)
	e.buf = append(e.buf, 0)
}

func (e *Encoder) Signature(sig string) {
	e.buf = append(e.buf, byte(len(sig)))
	e.buf = append(e.buf, sig...)
	e.buf = append(e.buf, 0)
}

func (e *Encoder) StringSlice(list []string) {
	e.pad(4)
	lenPos := len(e.buf)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, 0)
	start := len(e.buf)
	for _, s := range list {
		e.String(s)
	}
	binary.LittleEndian.PutUint32(e.buf[lenPos:], uint32(len(e.buf)-start))
}

func appendMessage(dst []byte, serial uint32, spec CallSpec) []byte {
	var e Encoder
	e.buf = dst
	base := len(e.buf)
	// 12-byte fixed header
	e.buf = append(e.buf, 'l', msgMethodCall, 0, 1)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, uint32(len(spec.Body)))
	e.buf = binary.LittleEndian.AppendUint32(e.buf, serial)

	// Header fields array a(yv)
	arrLenPos := len(e.buf)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, 0)
	arrStart := len(e.buf)

	padRel := func(align int) {
		for (len(e.buf)-base)%align != 0 {
			e.buf = append(e.buf, 0)
		}
	}
	addField := func(code byte, sig, val string) {
		padRel(8)
		e.buf = append(e.buf, code, byte(len(sig)))
		e.buf = append(e.buf, sig...)
		e.buf = append(e.buf, 0)
		if sig == "g" {
			e.buf = append(e.buf, byte(len(val)))
			e.buf = append(e.buf, val...)
			e.buf = append(e.buf, 0)
		} else {
			padRel(4)
			e.buf = binary.LittleEndian.AppendUint32(e.buf, uint32(len(val)))
			e.buf = append(e.buf, val...)
			e.buf = append(e.buf, 0)
		}
	}

	if spec.Path != "" {
		addField(hdrPath, "o", string(spec.Path))
	}
	if spec.Interface != "" {
		addField(hdrInterface, "s", spec.Interface)
	}
	if spec.Member != "" {
		addField(hdrMember, "s", spec.Member)
	}
	if spec.Dest != "" {
		addField(hdrDestination, "s", spec.Dest)
	}
	if spec.Signature != "" {
		addField(hdrSignature, "g", spec.Signature)
	}
	binary.LittleEndian.PutUint32(e.buf[arrLenPos:], uint32(len(e.buf)-arrStart))
	padRel(8)
	e.buf = append(e.buf, spec.Body...)
	return e.buf
}

// --- wire decoding ---

func readMessage(r *bufio.Reader) (msgType byte, order binary.ByteOrder, sig string, replySerial uint32, errName string, body []byte, err error) {
	var head [16]byte
	if _, err = io.ReadFull(r, head[:]); err != nil {
		return
	}
	switch head[0] {
	case 'l':
		order = binary.LittleEndian
	case 'B':
		order = binary.BigEndian
	default:
		err = fmt.Errorf("dbus: bad endianness %q", head[0])
		return
	}
	msgType = head[1]
	bodyLen := order.Uint32(head[4:8])
	hdrArrLen := order.Uint32(head[12:16])
	if hdrArrLen > 1<<20 || bodyLen > 64<<20 {
		err = errors.New("dbus: message too large")
		return
	}
	hdrPad := (8 - (16+hdrArrLen)%8) % 8
	hdrBuf := make([]byte, hdrArrLen+hdrPad)
	if _, err = io.ReadFull(r, hdrBuf); err != nil {
		return
	}
	// Parse header fields array; alignment is relative to offset 0 of message,
	// and hdrBuf starts at offset 16 (already 8-byte aligned!).
	dec := NewDecoder(hdrBuf[:hdrArrLen], order)
	for dec.Remaining() > 0 {
		if err = dec.Align(8); err != nil {
			return
		}
		if dec.Remaining() == 0 {
			break
		}
		var code byte
		code, err = dec.Byte()
		if err != nil {
			return
		}
		var vsig string
		vsig, err = dec.Signature()
		if err != nil {
			return
		}
		switch code {
		case hdrReplySerial:
			replySerial, err = dec.Uint32()
		case hdrErrorName:
			errName, err = dec.String()
		case hdrSignature:
			sig, err = dec.Signature()
		default:
			err = dec.Skip(vsig)
		}
		if err != nil {
			return
		}
	}
	if bodyLen > 0 {
		body = make([]byte, bodyLen)
		if _, err = io.ReadFull(r, body); err != nil {
			return
		}
	}
	return
}

// Decoder reads aligned D-Bus values from a byte slice.
type Decoder struct {
	b     []byte
	pos   int
	order binary.ByteOrder
}

func NewDecoder(b []byte, order binary.ByteOrder) *Decoder {
	if order == nil {
		order = binary.LittleEndian
	}
	return &Decoder{b: b, order: order}
}

func (d *Decoder) Pos() int       { return d.pos }
func (d *Decoder) Remaining() int { return len(d.b) - d.pos }

func (d *Decoder) Align(n int) error {
	rem := d.pos % n
	if rem != 0 {
		d.pos += n - rem
	}
	if d.pos > len(d.b) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (d *Decoder) Byte() (byte, error) {
	if d.pos >= len(d.b) {
		return 0, io.ErrUnexpectedEOF
	}
	v := d.b[d.pos]
	d.pos++
	return v, nil
}

func (d *Decoder) Bool() (bool, error) {
	u, err := d.Uint32()
	return u != 0, err
}

func (d *Decoder) Uint16() (uint16, error) {
	if err := d.Align(2); err != nil {
		return 0, err
	}
	if d.pos+2 > len(d.b) {
		return 0, io.ErrUnexpectedEOF
	}
	v := d.order.Uint16(d.b[d.pos:])
	d.pos += 2
	return v, nil
}

func (d *Decoder) Uint32() (uint32, error) {
	if err := d.Align(4); err != nil {
		return 0, err
	}
	if d.pos+4 > len(d.b) {
		return 0, io.ErrUnexpectedEOF
	}
	v := d.order.Uint32(d.b[d.pos:])
	d.pos += 4
	return v, nil
}

func (d *Decoder) Int32() (int32, error) {
	u, err := d.Uint32()
	return int32(u), err
}

func (d *Decoder) Uint64() (uint64, error) {
	if err := d.Align(8); err != nil {
		return 0, err
	}
	if d.pos+8 > len(d.b) {
		return 0, io.ErrUnexpectedEOF
	}
	v := d.order.Uint64(d.b[d.pos:])
	d.pos += 8
	return v, nil
}

func (d *Decoder) Int64() (int64, error) {
	u, err := d.Uint64()
	return int64(u), err
}

func (d *Decoder) Float64() (float64, error) {
	u, err := d.Uint64()
	return math.Float64frombits(u), err
}

func (d *Decoder) String() (string, error) {
	n, err := d.Uint32()
	if err != nil {
		return "", err
	}
	if uint64(n)+1 > uint64(len(d.b)-d.pos) {
		return "", io.ErrUnexpectedEOF
	}
	end := d.pos + int(n)
	s := string(d.b[d.pos:end])
	d.pos = end + 1 // skip trailing NUL
	return s, nil
}

func (d *Decoder) Signature() (string, error) {
	n, err := d.Byte()
	if err != nil {
		return "", err
	}
	end := d.pos + int(n)
	if end+1 > len(d.b) {
		return "", io.ErrUnexpectedEOF
	}
	s := string(d.b[d.pos:end])
	d.pos = end + 1
	return s, nil
}

// ArrayStart reads an array's byte length, aligns to elemAlign, and returns
// the end offset of the array in d.b.
func (d *Decoder) ArrayStart(elemAlign int) (int, error) {
	byteLen, err := d.Uint32()
	if err != nil {
		return 0, err
	}
	if err := d.Align(elemAlign); err != nil {
		return 0, err
	}
	if uint64(byteLen) > uint64(len(d.b)-d.pos) {
		return 0, io.ErrUnexpectedEOF
	}
	return d.pos + int(byteLen), nil
}

// Variant decodes a D-Bus variant into a Go value for common scalar/string/
// string-slice types, or skips complex values (returning nil, nil).
func (d *Decoder) Variant() (any, error) {
	sig, err := d.Signature()
	if err != nil {
		return nil, err
	}
	switch sig {
	case "s", "o":
		return d.String()
	case "g":
		return d.Signature()
	case "b":
		return d.Bool()
	case "y":
		return d.Byte()
	case "q":
		return d.Uint16()
	case "n":
		u, err := d.Uint16()
		return int16(u), err
	case "u":
		return d.Uint32()
	case "i":
		return d.Int32()
	case "t":
		return d.Uint64()
	case "x":
		return d.Int64()
	case "d":
		return d.Float64()
	case "as":
		end, err := d.ArrayStart(4)
		if err != nil {
			return nil, err
		}
		var out []string
		for d.pos < end {
			s, err := d.String()
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, d.Skip(sig)
	}
}

// PropMap decodes an a{sv} property dictionary, returning only keys present in
// want (or all decoded scalar/string/[]string keys if want is nil).
func (d *Decoder) PropMap(want map[string]bool) (map[string]any, error) {
	end, err := d.ArrayStart(8)
	if err != nil {
		return nil, err
	}
	size := 16
	if want != nil {
		size = len(want)
	}
	out := make(map[string]any, size)
	for d.pos < end {
		if err := d.Align(8); err != nil {
			return nil, err
		}
		k, err := d.String()
		if err != nil {
			return nil, err
		}
		if want != nil && !want[k] {
			vsig, err := d.Signature()
			if err != nil {
				return nil, err
			}
			if err := d.Skip(vsig); err != nil {
				return nil, err
			}
			continue
		}
		v, err := d.Variant()
		if err != nil {
			return nil, err
		}
		if v != nil {
			out[k] = v
		}
	}
	return out, nil
}

// Skip advances past a single complete D-Bus type described by sig.
func (d *Decoder) Skip(sig string) error {
	_, err := d.skipOne(sig, 0)
	return err
}

func alignOf(sig byte) int {
	switch sig {
	case 'y', 'g', 'v':
		return 1
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 'h', 's', 'o', 'a':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	}
	return 1
}

func nextComplete(sig string, i int) int {
	if i >= len(sig) {
		return i
	}
	switch sig[i] {
	case 'a':
		return nextComplete(sig, i+1)
	case '(':
		i++
		for i < len(sig) && sig[i] != ')' {
			i = nextComplete(sig, i)
		}
		if i < len(sig) {
			i++
		}
		return i
	case '{':
		i++
		for i < len(sig) && sig[i] != '}' {
			i = nextComplete(sig, i)
		}
		if i < len(sig) {
			i++
		}
		return i
	default:
		return i + 1
	}
}

func (d *Decoder) skipOne(sig string, i int) (int, error) {
	if i >= len(sig) {
		return i, nil
	}
	switch sig[i] {
	case 'y':
		_, err := d.Byte()
		return i + 1, err
	case 'n', 'q':
		_, err := d.Uint16()
		return i + 1, err
	case 'b', 'i', 'u', 'h':
		_, err := d.Uint32()
		return i + 1, err
	case 'x', 't', 'd':
		_, err := d.Uint64()
		return i + 1, err
	case 's', 'o':
		_, err := d.String()
		return i + 1, err
	case 'g':
		_, err := d.Signature()
		return i + 1, err
	case 'v':
		vsig, err := d.Signature()
		if err != nil {
			return i + 1, err
		}
		return i + 1, d.Skip(vsig)
	case 'a':
		if i+1 >= len(sig) {
			return len(sig), errors.New("dbus: truncated array signature")
		}
		end, err := d.ArrayStart(alignOf(sig[i+1]))
		if err != nil {
			return i + 1, err
		}
		d.pos = end
		return nextComplete(sig, i+1), nil
	case '(', '{':
		closeCh := byte(')')
		if sig[i] == '{' {
			closeCh = '}'
		}
		if err := d.Align(8); err != nil {
			return i, err
		}
		j := i + 1
		for j < len(sig) && sig[j] != closeCh {
			var err error
			j, err = d.skipOne(sig, j)
			if err != nil {
				return j, err
			}
		}
		if j < len(sig) {
			j++
		}
		return j, nil
	default:
		return i + 1, fmt.Errorf("dbus: unknown signature byte %q", sig[i])
	}
}
