// Package auto changes key presses on the PC: Snap Tap, counter-strafe, keys
// that do something else when held, and keys that lock down.
package auto

import "time"

// Mode says which of two opposite keys counts while both are held.
type Mode byte

const (
	Both Mode = iota
	Last
	First
	Neutral
)

// Rules lists keys by Windows scan code.
type Rules struct {
	Pairs     [][2]uint16
	Snap      Mode
	Strafe    time.Duration // 0 is off
	Hold      map[uint16]uint16
	HoldAfter time.Duration
	Lock      map[uint16]bool
}

// Empty reports whether the rules change nothing.
func (r Rules) Empty() bool {
	return (len(r.Pairs) == 0 || r.Snap == Both && r.Strafe == 0) && len(r.Hold) == 0 && len(r.Lock) == 0
}

// Out is a key event to send.
type Out struct {
	Key  uint16
	Down bool
}

type pair struct {
	key     [2]uint16
	held    [2]bool // by the user
	sent    [2]bool // what the game sees
	last    int
	tapping int // key pressed by the strafe, or -1
	tapEnds time.Time
}

type holdKey struct {
	down, holding bool
	due           time.Time
}

type lockKey struct{ locked, leaving bool }

// Engine decides what each key event becomes. It is not safe for concurrent use.
type Engine struct {
	rules Rules
	pairs []*pair
	holds map[uint16]*holdKey
	locks map[uint16]*lockKey
}

func New(r Rules) *Engine {
	e := &Engine{rules: r, holds: map[uint16]*holdKey{}, locks: map[uint16]*lockKey{}}
	if r.Snap != Both || r.Strafe > 0 {
		for _, k := range r.Pairs {
			e.pairs = append(e.pairs, &pair{key: k, tapping: -1})
		}
	}
	for k := range r.Hold {
		e.holds[k] = &holdKey{}
	}
	for k := range r.Lock {
		e.locks[k] = &lockKey{}
	}
	return e
}

func (p *pair) want(m Mode) [2]bool {
	if p.tapping >= 0 {
		return [2]bool{p.tapping == 0, p.tapping == 1}
	}
	if !p.held[0] || !p.held[1] {
		return p.held
	}
	switch m {
	case Last:
		return [2]bool{p.last == 0, p.last == 1}
	case First:
		return [2]bool{p.last == 1, p.last == 0}
	case Neutral:
		return [2]bool{}
	}
	return p.held
}

// sync lists what has to be sent to reach want, releases first.
func (p *pair) sync(want [2]bool) (out []Out) {
	for _, down := range []bool{false, true} {
		for i := range p.key {
			if want[i] == down && p.sent[i] != down {
				out = append(out, Out{p.key[i], down})
			}
		}
	}
	p.sent = want
	return out
}

func (e *Engine) pairKey(p *pair, i int, down bool, now time.Time) ([]Out, bool) {
	if down && p.held[i] {
		return nil, p.sent[i] // auto-repeat
	}
	wasSent := p.sent[i]
	p.held[i], p.tapping = down, -1
	if down {
		p.last = i
	} else if e.rules.Strafe > 0 && wasSent && !p.held[1-i] {
		p.tapping, p.tapEnds = 1-i, now.Add(e.rules.Strafe)
	}
	out := p.sync(p.want(e.rules.Snap))
	if len(out) == 1 && out[0] == (Out{p.key[i], down}) {
		return nil, true // nothing but the user's own event: leave it alone
	}
	return out, false
}

// Key handles an event from the keyboard. It returns events to send first,
// and whether the original should go through.
func (e *Engine) Key(k uint16, down bool, now time.Time) ([]Out, bool) {
	var before []Out
	if down {
		for other, h := range e.holds {
			if other != k && h.down && !h.holding {
				h.holding = true
				before = append(before, Out{e.rules.Hold[other], true})
			}
		}
	}
	out, pass := e.key(k, down, now)
	return append(before, out...), pass
}

func (e *Engine) key(k uint16, down bool, now time.Time) ([]Out, bool) {
	for _, p := range e.pairs {
		for i := range p.key {
			if p.key[i] == k {
				return e.pairKey(p, i, down, now)
			}
		}
	}
	if h := e.holds[k]; h != nil {
		return e.holdKey(h, k, down, now), false
	}
	if l := e.locks[k]; l != nil {
		return nil, l.key(down)
	}
	return nil, true
}

func (e *Engine) holdKey(h *holdKey, k uint16, down bool, now time.Time) []Out {
	was := *h
	if down {
		if !h.down {
			*h = holdKey{down: true, due: now.Add(e.rules.HoldAfter)}
		}
		return nil
	}
	*h = holdKey{}
	switch {
	case was.holding:
		return []Out{{e.rules.Hold[k], false}}
	case was.down:
		return []Out{{k, true}, {k, false}}
	}
	return nil
}

func (l *lockKey) key(down bool) bool {
	switch {
	case down && !l.locked:
		l.locked = true
		return true
	case down:
		l.leaving = true
		return false
	case l.leaving:
		*l = lockKey{}
		return true
	}
	return !l.locked
}

// Next is when Tick has work to do. It is zero when there is none.
func (e *Engine) Next() (t time.Time) {
	soonest := func(x time.Time) {
		if t.IsZero() || x.Before(t) {
			t = x
		}
	}
	for _, p := range e.pairs {
		if p.tapping >= 0 {
			soonest(p.tapEnds)
		}
	}
	for _, h := range e.holds {
		if h.down && !h.holding {
			soonest(h.due)
		}
	}
	return t
}

// Tick sends what is due.
func (e *Engine) Tick(now time.Time) (out []Out) {
	for _, p := range e.pairs {
		if p.tapping >= 0 && !now.Before(p.tapEnds) {
			p.tapping = -1
			out = append(out, p.sync(p.want(e.rules.Snap))...)
		}
	}
	for k, h := range e.holds {
		if h.down && !h.holding && !now.Before(h.due) {
			h.holding = true
			out = append(out, Out{e.rules.Hold[k], true})
		}
	}
	return out
}

// Release lets go of every key the user is not holding.
func (e *Engine) Release() (out []Out) {
	for _, p := range e.pairs {
		p.tapping = -1
		for i := range p.key {
			if p.sent[i] && !p.held[i] {
				p.sent[i] = false
				out = append(out, Out{p.key[i], false})
			}
		}
	}
	for k, h := range e.holds {
		if h.holding {
			out = append(out, Out{e.rules.Hold[k], false})
		}
		*h = holdKey{}
	}
	for k, l := range e.locks {
		if l.locked {
			out = append(out, Out{k, false})
		}
		*l = lockKey{}
	}
	return out
}
