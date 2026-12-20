package dbus

import (
	"context"
	"encoding/binary"
	"os"
	"testing"
	"time"
)

func TestEncoderDecoderRoundTrip(t *testing.T) {
	var e Encoder
	e.String("hello")
	e.Uint32(42)
	e.StringSlice([]string{"one", "two"})
	dec := NewDecoder(e.Bytes(), binary.LittleEndian)
	s, err := dec.String()
	if err != nil || s != "hello" {
		t.Fatalf("string: %q %v", s, err)
	}
	u, err := dec.Uint32()
	if err != nil || u != 42 {
		t.Fatalf("uint32: %d %v", u, err)
	}
	end, err := dec.ArrayStart(4)
	if err != nil {
		t.Fatalf("array: %v", err)
	}
	var got []string
	for dec.Pos() < end {
		v, err := dec.String()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("slice: %v", got)
	}
}

func TestSystemBusTimedate(t *testing.T) {
	if _, err := os.Stat(SystemSocket); err != nil {
		t.Skip("no system D-Bus socket")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var e Encoder
	e.String("org.freedesktop.timedate1")
	reply, err := System().Call(ctx, CallSpec{
		Dest:      "org.freedesktop.timedate1",
		Path:      "/org/freedesktop/timedate1",
		Interface: "org.freedesktop.DBus.Properties",
		Member:    "GetAll",
		Signature: "s",
		Body:      e.Bytes(),
	})
	if err != nil {
		t.Skipf("timedate1 unavailable: %v", err)
	}
	props, err := NewDecoder(reply.Body, reply.Order).PropMap(map[string]bool{"Timezone": true, "NTP": true, "NTPSynchronized": true})
	if err != nil {
		t.Fatal(err)
	}
	if tz, _ := props["Timezone"].(string); tz == "" {
		t.Errorf("empty Timezone in %+v", props)
	}
}
