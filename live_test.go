package comb

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveZero(t *testing.T) {
	var l Live
	if l.Matcher() != nil || l.Matcher().Contains("x") {
		t.Fatal("zero Live matched")
	}
	if err := l.Reload(); !errors.Is(err, ErrNoLoad) {
		t.Fatalf("Reload = %v", err)
	}
	l.Store(mustNew(t, List{Words: words("x", "kiwi")}, Options{}))
	if !l.Matcher().Contains("KIWI") {
		t.Fatal("stored matcher not used")
	}
}

func TestWatchFirstBuildFails(t *testing.T) {
	boom := errors.New("boom")
	if l, err := Watch(func() (List, error) { return List{}, boom }, Options{}); l != nil || !errors.Is(err, boom) {
		t.Fatalf("Watch = %v, %v", l, err)
	}
	empty := func() (List, error) { return List{Words: words("x", "...")}, nil }
	if l, err := Watch(empty, Options{}); l != nil || !errors.Is(err, ErrEmptyWord) {
		t.Fatalf("Watch = %v, %v", l, err)
	}
}

func TestLiveRun(t *testing.T) {
	var mu sync.Mutex
	list := List{Words: words("x", "kiwi")}
	fail := false
	var loads atomic.Int32
	load := func() (List, error) {
		loads.Add(1)
		mu.Lock()
		defer mu.Unlock()
		if fail {
			return List{}, errors.New("bad list")
		}
		return list, nil
	}
	notifyc := make(chan func(), 1)
	trigger := func(ctx context.Context, notify func()) error {
		notify() // the notification on start
		notifyc <- notify
		<-ctx.Done()
		return nil
	}
	stopped := errors.New("trigger gave up")
	failing := func(ctx context.Context, notify func()) error { return stopped }

	l, err := Watch(load, Options{}, trigger, failing)
	if err != nil {
		t.Fatal(err)
	}
	first := l.Matcher()
	errc := make(chan error, 4)
	l.OnError(func(err error) { errc <- err })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- l.Run(ctx) }()
	if err := <-errc; !errors.Is(err, stopped) {
		t.Fatalf("trigger error = %v", err)
	}
	notify := <-notifyc
	waitFor(t, func() bool { return loads.Load() == 2 })
	if l.Matcher() != first {
		t.Fatal("the notification on start rebuilt an unchanged list")
	}

	mu.Lock()
	list = List{Words: words("x", "plum")}
	mu.Unlock()
	notify()
	waitFor(t, func() bool { return l.Matcher().Contains("plum") })
	if l.Matcher().Contains("kiwi") {
		t.Fatal("old words kept")
	}

	// A stored matcher is replaced by the next reload even if the list is
	// unchanged.
	l.Store(nil)
	if err := l.Reload(); err != nil || !l.Matcher().Contains("plum") {
		t.Fatalf("Reload after Store = %v", err)
	}

	mu.Lock()
	fail = true
	mu.Unlock()
	notify()
	if err := <-errc; err == nil || err.Error() != "bad list" {
		t.Fatalf("reload error = %v", err)
	}
	if !l.Matcher().Contains("plum") {
		t.Fatal("failed reload dropped the matcher")
	}

	if err := l.Run(ctx); !errors.Is(err, errRunning) {
		t.Fatalf("second Run = %v", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run = %v", err)
	}
}

func TestLiveReportsToSlog(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	var calls atomic.Int32
	l, err := Watch(func() (List, error) {
		if calls.Add(1) > 1 {
			return List{}, errors.New("bad list")
		}
		return List{}, nil
	}, Options{}, func(ctx context.Context, notify func()) error {
		notify()
		notify() // coalesced or not, both reloads fail
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- l.Run(ctx) }()
	waitFor(t, func() bool { return calls.Load() > 1 })
	cancel()
	<-done
	if !bytes.Contains(buf.Bytes(), []byte("bad list")) {
		t.Fatalf("log = %q", buf.String())
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(time.Millisecond)
	}
}

// A slow load does not hold up Store, and a matcher stored meanwhile is kept.
func TestStoreDuringSlowReload(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	slow := false
	l, err := Watch(func() (List, error) {
		if slow {
			close(entered)
			<-release
			return List{Words: words("x", "late")}, nil
		}
		return List{Words: words("x", "first")}, nil
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	slow = true
	reloaded := make(chan error)
	go func() { reloaded <- l.Reload() }()
	<-entered

	stored := make(chan struct{})
	go func() {
		l.Store(mustNew(t, List{Words: words("x", "stored")}, Options{}))
		close(stored)
	}()
	select {
	case <-stored:
	case <-time.After(5 * time.Second):
		t.Fatal("Store waited for the load")
	}
	close(release)
	if err := <-reloaded; err != nil {
		t.Fatal(err)
	}
	if m := l.Matcher(); !m.Contains("stored") || m.Contains("late") {
		t.Fatal("the reload replaced the matcher stored while it ran")
	}
}

// A notification still pending when ctx ends does not load the list again.
func TestLiveRunStopsAfterCancel(t *testing.T) {
	for range 50 {
		ctx, cancel := context.WithCancel(t.Context())
		var notify func()
		loads := 0
		l, err := Watch(func() (List, error) {
			if loads++; loads == 2 {
				notify()
				cancel()
			}
			return List{}, nil
		}, Options{}, func(ctx context.Context, n func()) error {
			notify = n
			n()
			<-ctx.Done()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if loads != 2 {
			t.Fatalf("%d loads after Watch, want 1", loads-1)
		}
	}
}
