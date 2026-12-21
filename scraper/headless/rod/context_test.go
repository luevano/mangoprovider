package rod

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/go-rod/rod/lib/proto"
)

// a guard's error refuses Acquire before the browser is launched
func TestContextGuard(t *testing.T) {
	errNo := errors.New("no")
	launches := countLaunches()
	c := NewContext(nil, func(context.Context) error { return errNo })
	defer c.Close()
	if _, _, err := c.Acquire(context.Background()); !errors.Is(err, errNo) {
		t.Fatalf("err %v, want the guard's", err)
	}
	if n := launches.Load(); n != 0 {
		t.Errorf("%d launches, want 0", n)
	}
}

// a Context shares the browser with the transports; held, the browser isn't closed for being
// idle
func TestContext(t *testing.T) {
	needsChromium(t)
	defer func(timeout time.Duration) { idleTimeout = timeout }(idleTimeout)
	idleTimeout = 300 * time.Millisecond
	site := newSite(t)
	launches := countLaunches()
	tr := NewTransport(Options{}, nil)
	defer tr.Close()
	c := NewContext(nil, nil)

	browser, release, err := c.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, site.URL+"/page", nil)
	roundTrip(t, tr, req)
	time.Sleep(2 * idleTimeout)
	if browserOpen() == nil {
		t.Fatal("closed while a Context holds it")
	}
	page, err := browser.Page(proto.TargetCreateTarget{URL: site.URL + "/page"})
	if err != nil {
		t.Fatal(err)
	}
	page.MustWaitLoad().MustClose()
	if n := launches.Load(); n != 1 {
		t.Errorf("%d launches, want 1", n)
	}
	release()
	release()

	if err := c.Close(); err != nil {
		t.Error(err)
	}
	if _, _, err := c.Acquire(context.Background()); !errors.Is(err, errClosed) {
		t.Errorf("acquire after close: %v", err)
	}
	// the transport still uses it
	roundTrip(t, tr, req)
}
