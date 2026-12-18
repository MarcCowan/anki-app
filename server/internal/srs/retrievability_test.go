package srs

import (
	"testing"
	"time"
)

func TestRetrievabilityNewIsZero(t *testing.T) {
	r, err := Retrievability(NewCardState(t0), t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r != 0 {
		t.Fatalf("new card retrievability = %v, want 0", r)
	}
}

func TestRetrievabilityFallsOverTime(t *testing.T) {
	s := NewScheduler(0.9)
	c := reviewCard(t, s, t0, 0)
	soon, err := Retrievability(c, t0.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	later, err := Retrievability(c, t0.Add(60*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !(soon > later && later > 0 && soon <= 1) {
		t.Fatalf("retrievability after 1d = %v, after 60d = %v; want 1 >= first > second > 0", soon, later)
	}
}
