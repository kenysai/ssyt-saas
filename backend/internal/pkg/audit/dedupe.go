package audit

import (
	"strconv"
	"time"
)

// maxDedupeEntries bounds the memory a flood of distinct requests can take; beyond it reads pass through undeduped
// and anonymous failures are dropped.
const maxDedupeEntries = 20000

// anonymousFailure reports whether an event is a request by nobody signed in that did not succeed (a scanner, a
// forged or expired token, a failed sign-in, a forged callback): anyone on the network can produce as many of
// them as they like, so they are merged per address and bounded (see Recorder). A request of a party that proved
// who it is (Authentic: a WeCom callback with a valid signature) is not one: each of its failures is kept.
func anonymousFailure(ev Event) bool {
	return ev.UserID == "" && !ev.Authentic && ev.Outcome != OutcomeSuccess
}

// deduper merges identical reads (and the anonymous failures of one address) inside a window into one row whose
// repeat_count says how many there were. It is owned by the recorder's worker goroutine: no locking.
type deduper struct {
	window time.Duration
	perIP  int // most rows of anonymous failures one address may have open
	// entries by key; open counts the anonymous-failure entries of each address.
	entries map[string]*dedupeEntry
	open    map[string]int
}

type dedupeEntry struct {
	ev    Event
	first time.Time
}

func newDeduper(window time.Duration, perIP int) *deduper {
	return &deduper{window: window, perIP: perIP, entries: map[string]*dedupeEntry{}, open: map[string]int{}}
}

// eligible reports whether an event is merged: reads, and anonymous failures.
func (d *deduper) eligible(ev Event) bool {
	return ev.Category == CategoryRead || anonymousFailure(ev)
}

// dedupeKey: a signed-in user's reads merge when they are identical. Anonymous failures merge per address, method
// and route whatever the concrete path and query: a different id or query string on every request must not give
// a row each.
func dedupeKey(ev Event) string {
	if anonymousFailure(ev) {
		return "anon:" + ev.IP + "\x00" + ev.Method + "\x00" + ev.Route + "\x00" + ev.Action + "\x00" +
			ev.Outcome + "\x00" + strconv.Itoa(ev.Status)
	}
	return ev.UserID + "\x00" + ev.Method + "\x00" + ev.Route + "\x00" + ev.Path + "\x00" + ev.Query + "\x00" +
		ev.Outcome + "\x00" + strconv.Itoa(ev.Status)
}

// add merges ev into its window. It returns events that must be written now (the closed window of an earlier
// identical event, or a read when the table is full) and whether ev was dropped: an anonymous failure of an
// address that already has its share of rows open, or one that finds the table full.
func (d *deduper) add(ev Event, now time.Time) (out []Event, dropped bool) {
	k := dedupeKey(ev)
	if e, ok := d.entries[k]; ok {
		if now.Sub(e.first) < d.window {
			e.ev.RepeatCount += max(ev.RepeatCount, 1)
			return nil, false
		}
		out := []Event{e.ev}
		d.entries[k] = &dedupeEntry{ev: withCount(ev), first: now} // the address keeps the same number of rows open
		return out, false
	}
	anon := anonymousFailure(ev)
	if anon && d.open[ev.IP] >= d.perIP {
		return nil, true
	}
	if len(d.entries) >= maxDedupeEntries {
		if anon {
			return nil, true
		}
		return []Event{ev}, false
	}
	d.entries[k] = &dedupeEntry{ev: withCount(ev), first: now}
	if anon {
		d.open[ev.IP]++
	}
	return nil, false
}

func withCount(ev Event) Event {
	ev.RepeatCount = max(ev.RepeatCount, 1)
	return ev
}

func (d *deduper) remove(k string, e *dedupeEntry) {
	delete(d.entries, k)
	if anonymousFailure(e.ev) {
		if d.open[e.ev.IP] <= 1 {
			delete(d.open, e.ev.IP)
		} else {
			d.open[e.ev.IP]--
		}
	}
}

// expired removes and returns the windows that have closed.
func (d *deduper) expired(now time.Time) []Event {
	var out []Event
	for k, e := range d.entries {
		if now.Sub(e.first) >= d.window {
			out = append(out, e.ev)
			d.remove(k, e)
		}
	}
	return out
}

// all removes and returns every open window (flush and shutdown).
func (d *deduper) all() []Event {
	out := make([]Event, 0, len(d.entries))
	for k, e := range d.entries {
		out = append(out, e.ev)
		d.remove(k, e)
	}
	return out
}

// syncBudget lets the anonymous failures of one address be written synchronously, one row each, up to a limit
// per window; beyond it they take the merged, bounded path. It is shared by request goroutines.
type syncBudget struct {
	window time.Duration
	limit  int
	used   map[string]*budgetWindow
}

type budgetWindow struct {
	start time.Time
	n     int
}

// take reports whether the address may write one more event synchronously in its current window.
func (b *syncBudget) take(ip string, now time.Time) bool {
	w, ok := b.used[ip]
	if ok && now.Sub(w.start) >= b.window {
		ok = false
	}
	if !ok {
		if len(b.used) >= maxDedupeEntries {
			for k, old := range b.used {
				if now.Sub(old.start) >= b.window {
					delete(b.used, k)
				}
			}
			if len(b.used) >= maxDedupeEntries {
				return false
			}
		}
		w = &budgetWindow{start: now}
		b.used[ip] = w
	}
	if w.n >= b.limit {
		return false
	}
	w.n++
	return true
}
