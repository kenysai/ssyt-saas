package allocation

// AllocationState is where a person stands against the 100% they are expected to be assigned: over it, with nothing
// at all, or somewhere under it. A person at exactly 100% has no state.
//
// The threshold is decided here once: the dashboard counts the three, and the allocation page filters its rows by the
// same state it is told (?state=), so the page cannot count a person differently from the count that opened it.
type AllocationState string

const (
	StateOver  AllocationState = "over"
	StateIdle  AllocationState = "idle"
	StateUnder AllocationState = "under"
)

// StateOf is the state of a total of the day's assignments; exactly 100 is no state ("").
func StateOf(total int) AllocationState {
	switch {
	case total > 100:
		return StateOver
	case total == 0:
		return StateIdle
	case total < 100:
		return StateUnder
	}
	return ""
}

// EmployeeStatus is one person the day counts (see EmployedOn) and the raw total of the assignments they hold on it
// (see HeldOn). The total is not normalised: someone holding 120% is over, and the number says by how much.
type EmployeeStatus struct {
	EmployeeID        int
	TotalPct          int
	IsProjectResource bool
}

// State is where the person stands on that day.
func (s EmployeeStatus) State() AllocationState { return StateOf(s.TotalPct) }
