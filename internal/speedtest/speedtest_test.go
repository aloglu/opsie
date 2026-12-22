package speedtest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestRunAgainstALocalServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cdn-cgi/trace":
			io.WriteString(w, "fl=1\ncolo=TST\nloc=XX\n")
		case "/__down":
			n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
			buf := make([]byte, 32<<10)
			for n > 0 {
				k := min(n, len(buf))
				if _, err := w.Write(buf[:k]); err != nil {
					return
				}
				n -= k
			}
		case "/__up":
			_, _ = io.Copy(io.Discard, r.Body)
		}
	}))
	defer srv.Close()

	test := &Test{URL: srv.URL}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if far := test.Far(); far != 0 {
		t.Errorf("%v of it is done before it starts", far)
	}
	watched, back := make(chan struct{}), 0
	go func() { // how far it is only goes up
		defer close(watched)
		for was := 0.; was < 1 && ctx.Err() == nil; time.Sleep(time.Millisecond) {
			far := test.Far()
			if far < was || far > 1 {
				back++
			}
			was = far
		}
	}()
	res, err := test.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Server != "TST" || res.Ping <= 0 || res.Down <= 0 || res.Up <= 0 {
		t.Fatalf("result %+v", res)
	}
	// Both directions stop at their caps on a line this fast.
	if res.Moved < downCap || res.Moved > downCap+upCap+64<<20 {
		t.Errorf("moved %d MB, want about the caps", res.Moved>>20)
	}
	if <-watched; back > 0 || test.Far() != 1 {
		t.Errorf("it went back %d times, and ended at %v", back, test.Far())
	}
	if _, part := test.Found(); part != Done {
		t.Errorf("on part %d after the test", part)
	}

	path := filepath.Join(t.TempDir(), "state", "speedtest.json")
	for i := 0; i < keep+3; i++ {
		res.Ping = time.Duration(i)
		if _, err := Save(path, res); err != nil {
			t.Fatal(err)
		}
	}
	if list := Load(path); len(list) != keep || list[0].Ping != time.Duration(keep+2) {
		t.Fatalf("kept %d, newest %v", len(list), list[0].Ping)
	}
}
