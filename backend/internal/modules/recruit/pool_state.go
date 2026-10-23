package recruit

import "strings"

// The talent pool edit, as a pure function (no I/O).

// PoolFields are the reserve fields a pool candidate carries.
type PoolFields struct {
	Reason, Direction, Note *string
	Tags                    []string
}

// PoolEditInput is the body of PUT /candidates/:id/pool: each field that was sent replaces the stored one (null
// clears it), a field that was not sent stays as it is.
type PoolEditInput struct {
	Reason    Opt[string]   `json:"reason"`
	Direction Opt[string]   `json:"direction"`
	Tags      Opt[[]string] `json:"tags"`
	Note      Opt[string]   `json:"note"`
}

// Any says whether at least one field was sent.
func (in PoolEditInput) Any() bool {
	return in.Reason.Set || in.Direction.Set || in.Tags.Set || in.Note.Set
}

// maxEventValue is how much of an old or new text goes into the timeline event of an edit.
const maxEventValue = 60

// EditPool validates an edit of the reserve fields against what is stored. The sent fields follow the rules of
// ToPool (length limits, tags trimmed, emptied and made unique); it returns the cleaned fields as they are to be
// stored (all four, the unsent ones as they were) and the fields that really changed, for the timeline. Nothing
// but the reserve fields is touched: not when the candidate was reserved, not by whom.
func EditPool(cur PoolFields, in PoolEditInput) (PoolPatch, []fieldChange, error) {
	if !in.Any() {
		return PoolPatch{}, nil, ErrPoolEditEmpty
	}
	merged := PoolInput{Reason: deref(cur.Reason), Direction: deref(cur.Direction), Tags: cur.Tags, Note: deref(cur.Note)}
	if in.Reason.Set {
		merged.Reason = in.Reason.Or("")
	}
	if in.Direction.Set {
		merged.Direction = in.Direction.Or("")
	}
	if in.Tags.Set {
		merged.Tags = in.Tags.Or(nil)
	}
	if in.Note.Set {
		merged.Note = in.Note.Or("")
	}
	patch, err := cleanPool(merged)
	if err != nil {
		return PoolPatch{}, nil, err
	}

	var changes []fieldChange
	text := func(label string, old *string, now *string) {
		if deref(old) != deref(now) {
			changes = append(changes, fieldChange{label, truncateEvent(deref(old)), truncateEvent(deref(now))})
		}
	}
	text("储备原因", cur.Reason, patch.Reason)
	text("储备方向", cur.Direction, patch.Direction)
	if before, after := strings.Join(cur.Tags, "、"), strings.Join(patch.Tags, "、"); before != after {
		changes = append(changes, fieldChange{"储备标签", truncateEvent(before), truncateEvent(after)})
	}
	text("储备备注", cur.Note, patch.Note)
	return patch, changes, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func truncateEvent(s string) string {
	if t := truncateRunes(s, maxEventValue); t != s {
		return t + "..."
	}
	return s
}
