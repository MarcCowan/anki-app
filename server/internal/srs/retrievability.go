package srs

import (
	"fmt"
	"time"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"
)

// Retrievability is the estimated probability of recalling c at now, in 0..1.
// It is 0 for a card that has never been reviewed. It uses the default weights;
// desired retention does not affect the forgetting curve.
func Retrievability(c CardState, now time.Time) (float64, error) {
	r, err := fsrs.NewFSRS(fsrs.DefaultParam()).Retrievability(toFSRS(c), now)
	if err != nil {
		return 0, fmt.Errorf("srs: retrievability: %w", err)
	}
	return r, nil
}
