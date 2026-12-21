package rod

import (
	"context"
	"sync"

	"github.com/go-rod/rod"
	mango "github.com/luevano/mangoprovider"
)

// Context is a provider's handle on the process's shared headless browser: an incognito
// context of its own (cookies and storage aren't shared with other Contexts), made on the
// first Acquire. The browser is launched (and downloaded if needed) by the first Acquire of
// any Context and closed once unused for a few minutes or once every Context is closed.
type Context struct {
	log   *mango.Logger
	guard func(context.Context) error

	// ctx: done once closed, it stops a launch in progress
	ctx    context.Context
	cancel context.CancelFunc

	// guarded by shared.mu
	user      bool
	incognito *rod.Browser
	gen       int
}

// NewContext: The browser isn't launched until the first Acquire; log gets its launch and
// close messages. guard (optional) is called with each Acquire's ctx first: its error is
// Acquire's, the browser untouched.
func NewContext(log *mango.Logger, guard func(context.Context) error) *Context {
	ctx, cancel := context.WithCancel(context.Background())
	return &Context{log: log, guard: guard, ctx: ctx, cancel: cancel}
}

// Acquire returns the incognito context, the browser launched if needed; it isn't closed
// for being idle until release is called (more than once is fine). ctx cancels the launch,
// not the launched browser.
func (c *Context) Acquire(ctx context.Context) (browser *rod.Browser, release func(), err error) {
	if c.guard != nil {
		if err := c.guard(ctx); err != nil {
			return nil, nil, err
		}
	}
	browser, err = shared.acquire(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	return browser, sync.OnceFunc(func() { shared.release(c.log) }), nil
}

// Close stops a launch in progress and disposes the incognito context; the shared browser is
// closed (killed if that fails, its user data dir removed) once no Context uses it. Acquire
// fails after it.
func (c *Context) Close() error {
	c.cancel()
	return shared.leave(c)
}

// launchErr: err, or errClosed if Close stopped the launch.
func (c *Context) launchErr(ctx context.Context, err error) error {
	if c.ctx.Err() != nil {
		return errClosed
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
