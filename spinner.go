package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Spinner shows the current step with an animated wheel and elapsed time.
// On a terminal it redraws one line; otherwise it prints a single plain line per step.
type Spinner struct {
	out      io.Writer
	animate  bool
	interval time.Duration

	mu     sync.Mutex
	title  string
	start  time.Time
	stop   chan struct{}
	done   chan struct{}
	active bool
}

// NewSpinner writes to out; animation is enabled only when out is a terminal.
func NewSpinner(out io.Writer) *Spinner {
	return &Spinner{out: out, animate: isTerminal(out), interval: 100 * time.Millisecond}
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Start begins a step and returns a function that finishes it. Starting a new step finishes the previous one.
func (s *Spinner) Start(title string) (finish func()) {
	s.Stop()
	s.mu.Lock()
	s.title, s.start, s.active = title, time.Now(), true
	s.stop, s.done = make(chan struct{}), make(chan struct{})
	stop, done := s.stop, s.done
	s.mu.Unlock()

	if s.animate {
		go s.loop(stop, done)
	} else {
		fmt.Fprintf(s.out, "%s...\n", title)
		close(done)
	}
	return func() { s.finishStep(stop) }
}

// SetTitle changes the text of the running step, e.g. to show counts.
func (s *Spinner) SetTitle(title string) {
	s.mu.Lock()
	s.title = title
	s.mu.Unlock()
}

// Stop finishes the running step, if any.
func (s *Spinner) Stop() {
	s.mu.Lock()
	stop := s.stop
	s.mu.Unlock()
	if stop != nil {
		s.finishStep(stop)
	}
}

func (s *Spinner) finishStep(stop chan struct{}) {
	s.mu.Lock()
	if !s.active || s.stop != stop {
		s.mu.Unlock()
		return
	}
	s.active = false
	title, elapsed, done := s.title, time.Since(s.start), s.done
	s.mu.Unlock()

	close(stop)
	<-done
	if s.animate {
		fmt.Fprintf(s.out, "\r\033[K✓ %s (%s)\n", title, formatElapsed(elapsed))
	} else {
		fmt.Fprintf(s.out, "%s done (%s)\n", title, formatElapsed(elapsed))
	}
}

func (s *Spinner) loop(stop, done chan struct{}) {
	defer close(done)
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for i := 0; ; i++ {
		s.mu.Lock()
		title, elapsed := s.title, time.Since(s.start)
		s.mu.Unlock()
		fmt.Fprintf(s.out, "\r\033[K%s %s (%s)", spinnerFrames[i%len(spinnerFrames)], title, formatElapsed(elapsed))
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

func formatElapsed(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	d = d.Round(time.Second)
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

// stopOnWrite finishes the spinner before the first write, so streamed output doesn't collide with the animation.
type stopOnWrite struct {
	w  io.Writer
	sp *Spinner
}

func (s *stopOnWrite) Write(p []byte) (int, error) {
	s.sp.Stop()
	return s.w.Write(p)
}
