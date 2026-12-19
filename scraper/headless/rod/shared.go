package rod

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/launcher/flags"
	mango "github.com/luevano/mangoprovider"
)

// idleTimeout: How long the shared browser stays open without requests.
var idleTimeout = 3 * time.Minute

// shared: The process's one browser, used by every transport, each in its own incognito
// context.
var shared = newSharedBrowser()

// sharedBrowser is launched on the first request and closed once idleTimeout passed without
// requests or once every transport that used it is closed; its processes exit, their memory
// goes back to the system. The next request launches it again.
type sharedBrowser struct {
	// newLauncher: launcher.New, replaced in tests
	newLauncher func() *launcher.Launcher

	mu       sync.Mutex
	browser  *rod.Browser
	launcher *launcher.Launcher
	// gen counts the launches, a transport's incognito context is only valid on its gen
	gen int
	// inFlight: requests using the browser, it isn't closed while there are any
	inFlight int
	// users: transports that used the browser and aren't closed
	users   int
	lastUse time.Time
	idle    *time.Timer
}

func newSharedBrowser() *sharedBrowser {
	return &sharedBrowser{newLauncher: launcher.New}
}

// acquire: t's incognito context for a request, on the browser launched if needed (the
// context made again after a relaunch); call release once done with it. A failed launch is tried again by the next call; ctx (or t's Close) cancels
// the launch, not the launched browser; only t's Close (or downloadTimeout) cancels the
// download.
func (s *sharedBrowser) acquire(ctx context.Context, t *TransportRod) (*rod.Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.ctx.Err() != nil {
		return nil, errClosed
	}
	if s.browser == nil {
		if err := s.launch(ctx, t); err != nil {
			return nil, err
		}
	}
	if !t.user {
		t.user = true
		s.users++
	}
	if t.incognito == nil || t.gen != s.gen {
		incognito, err := s.browser.Incognito()
		if err != nil {
			s.closeUnused(t.log)
			return nil, fmt.Errorf("browser context: %w", err)
		}
		t.incognito, t.gen = incognito, s.gen
	}
	s.inFlight++
	return t.incognito, nil
}

// launch starts the browser, with s.mu held.
func (s *sharedBrowser) launch(ctx context.Context, t *TransportRod) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(t.ctx, cancel)
	defer stop()

	// the launch and cleanup are duplicated in luaprovider's lib/headless (no shared module
	// but libmangal, which shouldn't pull rod): keep both in sync.
	// leakless (kills chromium if mangal dies) only on linux: antiviruses flag its binary on
	// windows
	l := s.newLauncher().Leakless(runtime.GOOS == "linux").Context(ctx)
	if l.Get(flags.Bin) == "" {
		// rod's own download logs to stdout, which must stay clean (e.g. --json)
		// the download outlives the request's deadline (the next request uses it), only Close
		// stops it
		downloadCtx, cancelDownload := context.WithTimeout(context.WithoutCancel(ctx), downloadTimeout)
		defer cancelDownload()
		stopDownload := context.AfterFunc(t.ctx, cancelDownload)
		defer stopDownload()
		b := launcher.NewBrowser()
		b.Context = downloadCtx
		b.Logger = logger{t.log}
		if b.Validate() != nil {
			t.log.Status(ctx, "downloading chromium for the headless browser")
		}
		bin, err := b.Get()
		if err != nil {
			return t.launchErr(ctx, fmt.Errorf("download browser: %w", err))
		}
		l = l.Bin(bin)
	}
	t.log.Status(ctx, "starting the headless browser")
	u, err := l.Launch()
	if err != nil {
		// a browser that started but didn't answer is killed by Launch
		if l.PID() != 0 {
			cleanup(l)
		}
		return t.launchErr(ctx, fmt.Errorf("launch browser: %w", err))
	}
	// the browser outlives the request, its connection doesn't take the request's ctx
	browser := rod.New().ControlURL(u)
	if err := browser.Connect(); err != nil {
		l.Kill()
		cleanup(l)
		return fmt.Errorf("connect to browser: %w", err)
	}
	if ctx.Err() != nil {
		_ = browser.Close()
		cleanup(l)
		return t.launchErr(ctx, ctx.Err())
	}
	s.browser, s.launcher = browser, l
	s.gen++
	return nil
}

// release ends a request that got the browser from acquire.
func (s *sharedBrowser) release(log *mango.Logger) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight--
	s.lastUse = time.Now()
	s.closeUnused(log)
}

// closeUnused closes the browser if no transport uses it, else sets the idle timer, with
// s.mu held and no request in flight.
func (s *sharedBrowser) closeUnused(log *mango.Logger) {
	if s.inFlight > 0 {
		return
	}
	if s.users == 0 {
		s.close(log, "no provider uses it anymore")
		return
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	s.idle = time.AfterFunc(idleTimeout, func() { s.closeIdle(log) })
}

// closeIdle closes the browser once idleTimeout passed since the last request ended.
func (s *sharedBrowser) closeIdle(log *mango.Logger) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// a request started or ended since the timer was set (a later timer is set)
	if s.inFlight > 0 || time.Since(s.lastUse) < idleTimeout {
		return
	}
	s.close(log, fmt.Sprintf("unused for %s", idleTimeout))
}

// leave: t is closed, its incognito context (if on the current browser) is disposed. The
// browser is closed once no transport uses it.
func (s *sharedBrowser) leave(t *TransportRod) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var err error
	if t.incognito != nil && t.gen == s.gen && s.browser != nil {
		err = t.incognito.Close()
	}
	t.incognito = nil
	if !t.user {
		return err
	}
	t.user = false
	s.users--
	if s.users == 0 {
		s.closeUnused(t.log)
	}
	return err
}

// close closes the browser (killed if that fails) and removes its user data dir, with s.mu
// held.
func (s *sharedBrowser) close(log *mango.Logger, why string) {
	if s.idle != nil {
		s.idle.Stop()
	}
	if s.browser == nil {
		return
	}
	log.Log("closing the headless browser, %s", why)
	if err := s.browser.Close(); err != nil {
		log.Log("close the headless browser: %s", err)
		s.launcher.Kill()
	}
	cleanup(s.launcher)
	s.browser, s.launcher = nil, nil
}
