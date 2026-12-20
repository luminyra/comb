package comb

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
)

// Trigger tells a [Live] matcher when to reload its word list: [Live.Run] runs it on its
// own goroutine, it calls notify whenever the word list may have changed
// and returns when ctx is done. notify never blocks, and calls that arrive
// while a reload is pending count as one.
//
// The signature is that of conf.Trigger, so conf.Poll, conf.Signal,
// conf.Every and consul.Changes from the Luminyra conf module can be passed
// as they are, without comb importing conf.
type Trigger = func(ctx context.Context, notify func()) error

// errRunning reports a second concurrent [Live.Run].
var errRunning = errors.New("comb: Live.Run is already running")

// ErrNoLoad reports [Live.Reload] on a Live created without a load
// function.
var ErrNoLoad = errors.New("comb: Live has no load function")

// Live holds the current [Matcher] and replaces it as a whole while texts
// are being scanned, so word lists can change without a restart. Readers
// call [Live.Matcher] for each text, which costs one atomic load.
//
// Create one with [Watch] to reload the word list when its triggers fire,
// or use the zero value and call [Live.Store] with matchers built
// elsewhere, such as in a conf.Live OnChange function. The methods of Live
// are safe for concurrent use.
type Live struct {
	current  atomic.Pointer[Matcher]
	load     func() (List, error)
	opts     Options
	triggers []Trigger
	running  atomic.Bool

	reload   sync.Mutex // serializes reloads; held while loading and building
	mu       sync.Mutex // guards current's replacement, last, loaded and stores
	last     List       // the list the current matcher was built from
	loaded   bool       // whether last describes the current matcher
	stores   uint64     // counts Store calls, so a reload yields to one made meanwhile
	handlers sync.Mutex // guards errs
	errs     []func(error)
}

// Watch loads the word list, builds the first matcher with opts and returns
// a [Live] that reloads the list each time one of the triggers fires, once
// [Live.Run] runs. A reload builds a new matcher only when the list differs
// from the one the current matcher was built from, so a trigger that fires
// without a change, such as the notification a trigger sends when it
// starts, costs one load and no build. If the first load or build fails,
// Watch returns its error and no Live.
//
// load must return a list it does not modify afterwards.
func Watch(load func() (List, error), opts Options, triggers ...Trigger) (*Live, error) {
	l := &Live{load: load, opts: opts, triggers: slices.Clone(triggers)}
	if err := l.Reload(); err != nil {
		return nil, err
	}
	return l, nil
}

// Matcher returns the current matcher. It returns nil, which finds
// nothing, until a matcher is stored.
func (l *Live) Matcher() *Matcher { return l.current.Load() }

// Store replaces the current matcher. The next reload of a Live created by
// [Watch] builds a new matcher whatever the list. Store does not wait for a
// reload in progress; that reload then keeps the matcher Store stored.
func (l *Live) Store(m *Matcher) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.current.Store(m)
	l.loaded = false
	l.stores++
}

// OnError registers fn to receive the errors of reloads started by
// triggers and the errors triggers return. Without one they go to
// slog.Default.
func (l *Live) OnError(fn func(error)) {
	l.handlers.Lock()
	defer l.handlers.Unlock()
	l.errs = append(l.errs, fn)
}

// Reload loads the word list at once and, if it changed, builds and stores
// a new matcher. If loading or building fails, the current matcher stays
// and Reload returns the error. Reloads run one at a time, but loading and
// building do not hold up [Live.Store]: a matcher stored while Reload runs
// is kept, as if the reload had finished first.
func (l *Live) Reload() error {
	if l.load == nil {
		return ErrNoLoad
	}
	l.reload.Lock()
	defer l.reload.Unlock()
	l.mu.Lock()
	stores := l.stores
	l.mu.Unlock()
	list, err := l.load()
	if err != nil {
		return err
	}
	l.mu.Lock()
	same := l.loaded && l.stores == stores && slices.Equal(list.Words, l.last.Words) && slices.Equal(list.Allow, l.last.Allow)
	l.mu.Unlock()
	if same {
		return nil
	}
	m, err := New(list, l.opts)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stores != stores {
		return nil
	}
	l.current.Store(m)
	l.last, l.loaded = list, true
	return nil
}

func (l *Live) report(err error) {
	l.handlers.Lock()
	handlers := slices.Clone(l.errs)
	l.handlers.Unlock()
	if len(handlers) == 0 {
		slog.Default().Error("comb: reloading the word list failed; keeping the current one", "error", err)
		return
	}
	for _, fn := range handlers {
		fn(err)
	}
}

// Run runs the triggers and reloads each time one fires, until ctx is
// done; then it stops the triggers, waits for them and returns nil. A
// failed reload keeps the current matcher and goes to the [Live.OnError]
// functions. A trigger that returns an error stops and its error is
// reported the same way. Run returns an error at once if another Run is
// running. Its signature fits srv.Worker.
func (l *Live) Run(ctx context.Context) error {
	if !l.running.CompareAndSwap(false, true) {
		return errRunning
	}
	defer l.running.Store(false)

	kick := make(chan struct{}, 1)
	notify := func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()
	for _, trigger := range l.triggers {
		wg.Go(func() {
			if err := trigger(ctx, notify); err != nil && ctx.Err() == nil {
				l.report(err)
			}
		})
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-kick:
		}
		if err := l.Reload(); err != nil {
			l.report(err)
		}
	}
}
