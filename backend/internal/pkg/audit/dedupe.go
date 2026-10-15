package audit

import (
	"strconv"
	"time"
)

// maxDedupeEntries bounds the memory a flood of distinct requests can take; beyond it events pass through undeduped.
const maxDedupeEntries = 20000

// deduper merges identical reads (and identical anonymous refusals) inside a window into one row whose
// repeat_count says how many there were. It is owned by the recorder's worker goroutine: no locking.
type deduper struct {
	window  time.Duration
	entries map[string]*dedupeEntry
}

type dedupeEntry struct {
	ev    Event
	first time.Time
}

func newDeduper(window time.Duration) *deduper {
	return &deduper{window: window, entries: map[string]*dedupeEntry{}}
}

// eligible reports whether an event is merged: reads, and refusals that have no user (scanners, expired tokens).
func (d *deduper) eligible(ev Event) bool {
	return ev.Category == CategoryRead || (ev.UserID == "" && ev.Outcome == OutcomeDenied)
}

func dedupeKey(ev Event) string {
	who := ev.UserID
	if who == "" {
		who = "ip:" + ev.IP
	}
	return who + "\x00" + ev.Method + "\x00" + ev.Route + "\x00" + ev.Path + "\x00" + ev.Query + "\x00" +
		ev.Outcome + "\x00" + strconv.Itoa(ev.Status)
}

// add merges ev into its window. It returns events that must be written now: the closed window of an earlier
// identical event, or ev itself when the table is full.
func (d *deduper) add(ev Event, now time.Time) []Event {
	k := dedupeKey(ev)
	if e, ok := d.entries[k]; ok {
		if now.Sub(e.first) < d.window {
			e.ev.RepeatCount += max(ev.RepeatCount, 1)
			return nil
		}
		out := []Event{e.ev}
		d.entries[k] = &dedupeEntry{ev: withCount(ev), first: now}
		return out
	}
	if len(d.entries) >= maxDedupeEntries {
		return []Event{ev}
	}
	d.entries[k] = &dedupeEntry{ev: withCount(ev), first: now}
	return nil
}

func withCount(ev Event) Event {
	ev.RepeatCount = max(ev.RepeatCount, 1)
	return ev
}

// expired removes and returns the windows that have closed.
func (d *deduper) expired(now time.Time) []Event {
	var out []Event
	for k, e := range d.entries {
		if now.Sub(e.first) >= d.window {
			out = append(out, e.ev)
			delete(d.entries, k)
		}
	}
	return out
}

// all removes and returns every open window (flush and shutdown).
func (d *deduper) all() []Event {
	out := make([]Event, 0, len(d.entries))
	for k, e := range d.entries {
		out = append(out, e.ev)
		delete(d.entries, k)
	}
	return out
}
