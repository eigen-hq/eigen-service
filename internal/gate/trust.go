package gate

import "time"

// Past is one answer the agent wrote to a topic, the newest first in lists.
type Past struct {
	Changed bool // a person rewrote more than a word or two
	Unhappy bool // the customer came back because it did not help
	At      time.Time
}

const (
	// Streak is how many answers in a row went out unchanged before it asks to be trusted.
	Streak = 8
	// Longer is the streak after someone said "not yet".
	Longer = 20
)

// Ready says whether it may ask to answer a topic alone, and after how many in a row.
// asked is when it asked last and heard no; the zero time when it never did.
func Ready(past []Past, asked time.Time) (inARow int, ready bool) {
	for _, p := range past {
		if p.Changed || p.Unhappy {
			break
		}
		if !asked.IsZero() && !p.At.After(asked) {
			break
		}
		inARow++
	}
	if asked.IsZero() {
		return inARow, inARow >= Streak
	}
	return inARow, inARow >= Longer
}
