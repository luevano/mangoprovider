package rod

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/launcher/flags"
)

// needsChromium: The tests get a shared browser of their own, closed at the end.
func needsChromium(t *testing.T) {
	t.Helper()
	if testing.Short() || launcher.NewBrowser().Validate() != nil {
		t.Skip("needs rod's chromium already downloaded")
	}
	shared = newSharedBrowser()
	t.Cleanup(func() {
		shared.mu.Lock()
		defer shared.mu.Unlock()
		shared.close(nil, "test done")
	})
}

// countLaunches: How many times the shared browser was launched.
func countLaunches() *atomic.Int32 {
	var n atomic.Int32
	shared.newLauncher = func() *launcher.Launcher {
		n.Add(1)
		return launcher.New()
	}
	return &n
}

// browserOpen: The shared browser, nil if closed.
func browserOpen() *launcher.Launcher {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	return shared.launcher
}

// processesOf: Processes started with the user data dir (chromium's tree, leakless).
func processesOf(t *testing.T, dir string) []string {
	t.Helper()
	cmdlines, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	var found []string
	for _, path := range cmdlines {
		if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b), dir) {
			found = append(found, path)
		}
	}
	return found
}

func newSite(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", http.StatusFound)
			return
		case "/missing":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`<html><body>not here</body></html>`))
			return
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "set", Value: "1", Path: "/"})
		case "/slow":
			time.Sleep(time.Second)
		case "/limited":
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		var cookies []string
		for _, c := range r.Cookies() {
			cookies = append(cookies, c.Name+"="+c.Value)
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><p id="path">` + r.URL.Path + `</p><p id="cookies">` + strings.Join(cookies, ",") +
			`</p><p id="referer">` + r.Referer() + `</p><p id="js"></p><script>document.getElementById("js").textContent = "ran"</script></body></html>`))
	}))
	t.Cleanup(server.Close)
	return server
}

func roundTrip(t *testing.T, tr *TransportRod, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func TestRoundTrip(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	tr := NewTransport(Options{}, nil)
	defer tr.Close()

	req, _ := http.NewRequest(http.MethodGet, site.URL+"/page", nil)
	req.Header.Set("Cookie", "a=1; b=2")
	req.Header.Set("Referer", site.URL+"/")
	resp, body := roundTrip(t, tr, req)
	for _, want := range []string{`<p id="cookies">a=1,b=2</p>`, `<p id="referer">` + site.URL + `/</p>`, `<p id="js">ran</p>`} {
		if !strings.Contains(body, want) {
			t.Errorf("body %s: missing %s", body, want)
		}
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Errorf("got %d, %v", resp.StatusCode, resp.Header)
	}
}

func TestRoundTripStatus(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	tr := NewTransport(Options{}, nil)
	defer tr.Close()

	req, _ := http.NewRequest(http.MethodGet, site.URL+"/missing", nil)
	if resp, _ := roundTrip(t, tr, req); resp.StatusCode != http.StatusNotFound {
		t.Errorf("got %d, want the page's 404", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodGet, site.URL+"/limited", nil)
	if resp, _ := roundTrip(t, tr, req); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "7" {
		t.Errorf("got %d, %v, want the 429 with its Retry-After", resp.StatusCode, resp.Header)
	}
	// the final url after redirects, like a direct request
	req, _ = http.NewRequest(http.MethodGet, site.URL+"/old", nil)
	resp, body := roundTrip(t, tr, req)
	if resp.StatusCode != http.StatusOK || resp.Request == nil || resp.Request.URL.String() != site.URL+"/new" || !strings.Contains(body, "/new") {
		t.Errorf("got %d, %v, want 200 from %s/new", resp.StatusCode, resp.Request, site.URL)
	}
}

func TestAction(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	tr := NewTransport(Options{}, nil)
	defer tr.Close()

	ctx := WithAction(context.Background(), func(p *rod.Page) error {
		_, err := p.Eval(`() => document.getElementById("path").textContent = "changed"`)
		return err
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, site.URL+"/page", nil)
	if _, body := roundTrip(t, tr, req); !strings.Contains(body, `<p id="path">changed</p>`) {
		t.Errorf("the action didn't run: %s", body)
	}
}

// a failed launch isn't kept, the next request tries again
func TestLaunchRetried(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	tr := NewTransport(Options{}, nil)
	defer tr.Close()

	shared.newLauncher = func() *launcher.Launcher { return launcher.New().Bin("/nonexistent/chromium") }
	req, _ := http.NewRequest(http.MethodGet, site.URL+"/page", nil)
	if _, err := tr.RoundTrip(req); err == nil {
		t.Fatal("wanted the launch to fail")
	}
	shared.newLauncher = launcher.New
	roundTrip(t, tr, req)
}

// a cancelled request doesn't launch the browser
func TestLaunchCanceled(t *testing.T) {
	needsChromium(t)
	tr := NewTransport(Options{}, nil)
	defer tr.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1/", nil)
	if _, err := tr.RoundTrip(req); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
	if browserOpen() != nil {
		t.Error("a cancelled request launched the browser")
	}
}

// Close stops the browser and removes its user data dir
func TestClose(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	tr := NewTransport(Options{}, nil)
	req, _ := http.NewRequest(http.MethodGet, site.URL+"/page", nil)
	roundTrip(t, tr, req)

	dir := browserOpen().Get(flags.UserDataDir)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("user data dir: %v", err)
	}
	if err := tr.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("user data dir %s left behind: %v", dir, err)
	}
	if _, err := tr.RoundTrip(req); err == nil {
		t.Error("a closed transport launched again")
	}
	if err := tr.Close(); err != nil {
		t.Errorf("second close: %v", err)
	}
}

// Close during the launch stops it, no browser left behind
func TestCloseWhileLaunching(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	tr := NewTransport(Options{}, nil)
	launched := make(chan *launcher.Launcher, 1)
	shared.newLauncher = func() *launcher.Launcher {
		l := launcher.New()
		launched <- l
		return l
	}

	done := make(chan error, 1)
	go func() {
		req, _ := http.NewRequest(http.MethodGet, site.URL+"/page", nil)
		_, err := tr.RoundTrip(req)
		done <- err
	}()
	l := <-launched
	if err := tr.Close(); err != nil {
		t.Error(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the request didn't end")
	}
	if dir := l.Get(flags.UserDataDir); dir != "" {
		time.Sleep(100 * time.Millisecond)
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("user data dir %s left behind: %v", dir, err)
		}
	}
}

// one browser for every transport, each in a context of its own
func TestShared(t *testing.T) {
	needsChromium(t)
	site := newSite(t)
	launches := countLaunches()
	one, other := NewTransport(Options{}, nil), NewTransport(Options{}, nil)
	defer other.Close()

	req, _ := http.NewRequest(http.MethodGet, site.URL+"/set", nil)
	roundTrip(t, one, req)
	req, _ = http.NewRequest(http.MethodGet, site.URL+"/page", nil)
	if _, body := roundTrip(t, one, req); !strings.Contains(body, `<p id="cookies">set=1</p>`) {
		t.Errorf("the cookie set by the site is missing: %s", body)
	}
	if _, body := roundTrip(t, other, req); !strings.Contains(body, `<p id="cookies"></p>`) {
		t.Errorf("another transport's cookie leaked: %s", body)
	}

	var wg sync.WaitGroup
	for range 4 {
		for _, tr := range []*TransportRod{one, other} {
			wg.Go(func() {
				if _, err := tr.RoundTrip(req); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	if n := launches.Load(); n != 1 {
		t.Errorf("%d launches, want 1", n)
	}

	// still used by the other one
	if err := one.Close(); err != nil {
		t.Error(err)
	}
	l := browserOpen()
	if l == nil {
		t.Fatal("closing one transport closed the shared browser")
	}
	roundTrip(t, other, req)
	if err := other.Close(); err != nil {
		t.Error(err)
	}
	if browserOpen() != nil {
		t.Error("the browser is still open without transports")
	}
	if found := processesOf(t, l.Get(flags.UserDataDir)); len(found) != 0 {
		t.Errorf("processes left: %v", found)
	}
}

// the browser is closed once unused for idleTimeout, never with a request in flight, and
// launched again by the next request
func TestIdleClose(t *testing.T) {
	needsChromium(t)
	defer func(timeout time.Duration) { idleTimeout = timeout }(idleTimeout)
	idleTimeout = 300 * time.Millisecond
	site := newSite(t)
	launches := countLaunches()
	tr := NewTransport(Options{}, nil)
	defer tr.Close()

	req, _ := http.NewRequest(http.MethodGet, site.URL+"/set", nil)
	roundTrip(t, tr, req)
	slow, _ := http.NewRequest(http.MethodGet, site.URL+"/slow", nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		roundTrip(t, tr, slow)
	}()
	time.Sleep(200 * time.Millisecond)
	req, _ = http.NewRequest(http.MethodGet, site.URL+"/page", nil)
	roundTrip(t, tr, req)
	time.Sleep(2 * idleTimeout)
	l := browserOpen()
	if l == nil {
		t.Fatal("closed with a request in flight")
	}
	if found := processesOf(t, l.Get(flags.UserDataDir)); len(found) < 2 {
		t.Errorf("found %v, want leakless and chromium's processes", found)
	}
	<-done

	deadline := time.Now().Add(5 * time.Second)
	for browserOpen() != nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if browserOpen() != nil {
		t.Fatal("the idle browser wasn't closed")
	}
	dir := l.Get(flags.UserDataDir)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("user data dir %s left behind: %v", dir, err)
	}
	if found := processesOf(t, dir); len(found) != 0 {
		t.Errorf("processes left: %v", found)
	}

	// a new browser and context: the cookie went with the old one
	if _, body := roundTrip(t, tr, req); !strings.Contains(body, `<p id="cookies"></p>`) {
		t.Errorf("got %s", body)
	}
	if n := launches.Load(); n != 2 {
		t.Errorf("%d launches, want 2", n)
	}
}

func TestRequestCookies(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://site/manga", nil)
	req.Header.Set("Cookie", "a=1; b=x=y")
	var got []string
	for _, c := range requestCookies(req) {
		got = append(got, c.Name+"="+c.Value+" "+c.URL)
	}
	if want := "a=1 https://site/manga,b=x=y https://site/manga"; strings.Join(got, ",") != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
