package term

import (
	"io"
	"os"
	"syscall"
	"unsafe"

	"github.com/charmbracelet/colorprofile"
)

type termiosState struct {
	fd   int
	orig syscall.Termios
	raw  bool
}

func makeRaw(fd int) (*termiosState, error) {
	var orig syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCGETS, uintptr(unsafe.Pointer(&orig))); errno != 0 {
		return nil, errno
	}
	raw := orig
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCSETS, uintptr(unsafe.Pointer(&raw))); errno != 0 {
		return nil, errno
	}
	return &termiosState{fd: fd, orig: orig, raw: true}, nil
}

func (t *termiosState) restore() {
	if t == nil || !t.raw {
		return
	}
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, uintptr(t.fd), syscall.TCSETS, uintptr(unsafe.Pointer(&t.orig)))
	t.raw = false
}

func (t *termiosState) reenter() {
	if t == nil || t.raw {
		return
	}
	raw := t.orig
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(t.fd), syscall.TCSETS, uintptr(unsafe.Pointer(&raw))); errno == 0 {
		t.raw = true
	}
}

type winsize struct {
	Row, Col, Xpixel, Ypixel uint16
}

func ttySize(fd int) (w, h int, ok bool) {
	var ws winsize
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws))); errno != 0 || ws.Col == 0 || ws.Row == 0 {
		return 0, 0, false
	}
	return int(ws.Col), int(ws.Row), true
}

func isTTY(fd int) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

type pollFD struct {
	FD      int32
	Events  int16
	Revents int16
}

const (
	pollIN   = 0x001
	pollHUP  = 0x010
	pollERR  = 0x008
	pollNVAL = 0x020
)

// pollTwo waits for readability on fd1 or fd2 (or timeoutMs < 0 for infinite).
// Uses Linux SYS_PPOLL which exists on both amd64 and arm64.
func pollTwo(fd1, fd2 int, timeoutMs int) (r1, r2 bool, err error) {
	fds := [2]pollFD{
		{FD: int32(fd1), Events: pollIN},
		{FD: int32(fd2), Events: pollIN},
	}
	var ts *syscall.Timespec
	if timeoutMs >= 0 {
		t := syscall.Timespec{
			Sec:  int64(timeoutMs / 1000),
			Nsec: int64(timeoutMs%1000) * 1_000_000,
		}
		ts = &t
	}
	for {
		n, _, errno := syscall.Syscall6(
			syscall.SYS_PPOLL,
			uintptr(unsafe.Pointer(&fds[0])),
			2,
			uintptr(unsafe.Pointer(ts)),
			0,
			0,
			0,
		)
		if errno == syscall.EINTR {
			continue
		}
		if errno != 0 {
			return false, false, errno
		}
		if n == 0 {
			return false, false, nil
		}
		return fds[0].Revents&(pollIN|pollHUP|pollERR) != 0, fds[1].Revents&(pollIN|pollHUP|pollERR) != 0, nil
	}
}

// detectColorProfile detects terminal color depth from environment variables
// without issuing blocking PTY capability queries.
func detectColorProfile(out io.Writer) colorprofile.Profile {
	return colorprofile.Detect(out, os.Environ())
}
