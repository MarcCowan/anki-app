package store

import (
	"context"
	"testing"
)

func TestDeckStatesReturnsEveryStateInDeck(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	d := mustDeck(t, s, "D")
	other := mustDeck(t, s, "Other")
	two := true
	a := mustCard(t, s, d.ID, "a", t0)
	b, err := s.CreateCard(ctx, d.ID, NewCard{Front: "b", Back: "B", TwoSided: &two}, t0)
	if err != nil {
		t.Fatal(err)
	}
	mustCard(t, s, other.ID, "x", t0)

	got, err := s.DeckStates(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d states, want 3 (one for a, two for b)", len(got))
	}
	cards := map[int64]int{}
	for _, st := range got {
		if st.DeckID != d.ID {
			t.Errorf("state %d is in deck %d, want %d", st.ID, st.DeckID, d.ID)
		}
		cards[st.CardID]++
	}
	if cards[a.ID] != 1 || cards[b.ID] != 2 {
		t.Fatalf("states per card = %v, want a:1 b:2", cards)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].ID >= got[i].ID {
			t.Fatalf("states not in id order: %d then %d", got[i-1].ID, got[i].ID)
		}
	}
}

func TestDeckStatesPlanUsesIndex(t *testing.T) {
	s := openTest(t)
	plan := explain(t, s, qDeckStates, int64(1))
	if !usesIndex(plan, "review_states_deck_state_due") {
		t.Fatalf("DeckStates plan does not use review_states_deck_state_due: %s", plan)
	}
}
