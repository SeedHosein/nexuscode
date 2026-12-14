package engine

// Parallel work slots (FR-21.5, v1.8.0): company agents share one limiter so
// the user can cap how many agents are "running" at once. A slot is held only
// for real work — a provider call, or a tool execution (a command that runs,
// a file read, or a wait for the user's permission). Coordination tools that
// merely wait for employees (company hire/talk) implement SlotSkipper and
// never occupy a slot, so a manager blocked on its team is not counted as
// running and its employees can use the freed capacity.

import (
	"context"
	"sync"
)

// Slots bounds the number of concurrently working agents. max <= 0 means
// unlimited. Acquire blocks until a slot frees or ctx is cancelled.
type Slots struct {
	mu      sync.Mutex
	sem     chan slotToken
	max     int
	active  int
	waiting int
}

type slotToken struct{}

// NewSlots builds a limiter; max <= 0 means unlimited.
func NewSlots(max int) *Slots {
	if max <= 0 {
		return &Slots{sem: make(chan slotToken, 1), max: 0}
	}
	s := &Slots{sem: make(chan slotToken, max), max: max}
	for i := 0; i < max; i++ { // a counting semaphore starts full
		s.sem <- slotToken{}
	}
	return s
}

// Acquire takes one work slot (blocking) and returns its release func.
// Unlimited limiters never block — they only track the active count.
func (s *Slots) Acquire(ctx context.Context) (func(), error) {
	if s.max <= 0 {
		s.mu.Lock()
		s.active++
		s.mu.Unlock()
		return func() {
			s.mu.Lock()
			s.active--
			s.mu.Unlock()
		}, nil
	}
	s.mu.Lock()
	s.waiting++
	s.mu.Unlock()
	select {
	case tok := <-s.sem:
		s.mu.Lock()
		s.waiting--
		s.active++
		s.mu.Unlock()
		release := func() {
			s.mu.Lock()
			s.active--
			s.mu.Unlock()
			s.sem <- tok
		}
		return release, nil
	case <-ctx.Done():
		s.mu.Lock()
		s.waiting--
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Active reports how many agents currently hold a work slot.
func (s *Slots) Active() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// Waiting reports how many agents are queued for a slot.
func (s *Slots) Waiting() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waiting
}

// Max returns the configured cap (0 = unlimited).
func (s *Slots) Max() int { return s.max }

// SlotSkipper marks coordination tools that wait for other agents; they run
// without occupying a work slot.
type SlotSkipper interface {
	SkipSlot() bool
}

// withSlot runs fn while holding one work slot (no-op when unlimited-by-nil).
func (e *Engine) withSlot(ctx context.Context, fn func() error) error {
	if e.opts.Slots == nil {
		return fn()
	}
	release, err := e.opts.Slots.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return fn()
}
