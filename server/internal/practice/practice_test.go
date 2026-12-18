package practice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"anki-app/server/internal/clock"
	"anki-app/server/internal/srs"
	"anki-app/server/internal/store"
)

var t0 = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

const deckID = 1

// fakeReader is an in-memory deck. Cards are keyed by id; each state names its card.
type fakeReader struct {
	states []store.ReviewState
	cards  map[int64]store.Card
}

func (f *fakeReader) GetDeck(_ context.Context, id int64) (store.Deck, error) {
	if id != deckID {
		return store.Deck{}, store.ErrNotFound
	}
	return store.Deck{ID: id, Name: "D"}, nil
}

func (f *fakeReader) GetCard(_ context.Context, id int64) (store.Card, error) {
	c, ok := f.cards[id]
	if !ok {
		return store.Card{}, store.ErrNotFound
	}
	return c, nil
}

func (f *fakeReader) DeckStates(_ context.Context, id int64) ([]store.ReviewState, error) {
	if id != deckID {
		return []store.ReviewState{}, nil
	}
	return slices.Clone(f.states), nil
}

// add puts a one-sided card in the deck whose state id and card id are both id.
func (f *fakeReader) add(id int64, sched srs.CardState) {
	if f.cards == nil {
		f.cards = map[int64]store.Card{}
	}
	f.cards[id] = store.Card{ID: id, DeckID: deckID, Front: fmt.Sprintf("front %d", id), Back: "back"}
	f.states = append(f.states, store.ReviewState{ID: id, CardID: id, DeckID: deckID, Sched: sched})
}

func (f *fakeReader) remove(id int64) {
	f.states = slices.DeleteFunc(f.states, func(s store.ReviewState) bool { return s.ID == id })
	delete(f.cards, id)
}

func newState() srs.CardState { return srs.NewCardState(t0) }

// reviewed is a Review state last seen 5 days ago with the given stability (days).
func reviewed(stability float64) srs.CardState {
	return srs.CardState{State: srs.Review, Due: t0.Add(24 * time.Hour), Stability: stability, Difficulty: 5,
		Reps: 3, LastReview: t0.Add(-5 * 24 * time.Hour)}
}

// atEnd always picks the last position, so New states keep their id order at the end.
func atEnd(n int) int { return n - 1 }

func newService(r *fakeReader, intN func(int) int) *Service {
	return &Service{Store: r, Clock: &clock.Fake{T: t0}, IntN: intN}
}

func order(s *Service) []int64 {
	q := s.queues[deckID]
	out := make([]int64, len(q.items))
	for i, it := range q.items {
		out[i] = it.stateID
	}
	return out
}

func mustNext(t *testing.T, s *Service) Current {
	t.Helper()
	c, err := s.Next(context.Background(), deckID)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func mustAnswer(t *testing.T, s *Service, c Current, r srs.Rating) {
	t.Helper()
	if err := s.Answer(context.Background(), deckID, c.StateID, c.Version, r); err != nil {
		t.Fatal(err)
	}
}

func TestStartOrderWeakestFirstNewAtRandom(t *testing.T) {
	r := &fakeReader{}
	r.add(1, reviewed(100)) // strong
	r.add(2, newState())
	r.add(3, reviewed(1)) // weakest
	r.add(4, reviewed(10))
	r.add(5, newState())
	picks := []int{0, 2} // state 2 at the front, then state 5 at index 2
	s := newService(r, func(n int) int { p := picks[0]; picks = picks[1:]; return min(p, n-1) })

	c := mustNext(t, s)
	if want := []int64{2, 3, 5, 4, 1}; !slices.Equal(order(s), want) {
		t.Fatalf("order = %v, want %v", order(s), want)
	}
	if c.StateID != 2 || c.Card.ID != 2 || c.Size != 5 || c.Empty {
		t.Fatalf("current = %+v, want state 2 of 5", c)
	}
}

func TestMovesAfterRating(t *testing.T) {
	cases := []struct {
		rating srs.Rating
		n      int
		want   int // index of the answered state afterwards
	}{
		{srs.Again, 100, 5},
		{srs.Hard, 100, 20},
		{srs.Good, 100, 75},
		{srs.Easy, 100, 99},
		{srs.Hard, 94, 19},
		{srs.Good, 94, 71},
		{srs.Again, 3, 2}, // never past the end
		{srs.Hard, 3, 1},  // at least one place back
		{srs.Good, 1, 0},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("rating %d of %d", tc.rating, tc.n), func(t *testing.T) {
			r := &fakeReader{}
			for i := 1; i <= tc.n; i++ {
				r.add(int64(i), newState())
			}
			s := newService(r, atEnd)
			c := mustNext(t, s)
			mustAnswer(t, s, c, tc.rating)
			if got := slices.Index(order(s), c.StateID); got != tc.want {
				t.Fatalf("answered state at index %d, want %d", got, tc.want)
			}
			if len(order(s)) != tc.n {
				t.Fatalf("queue length %d, want %d", len(order(s)), tc.n)
			}
		})
	}
}

func TestAnswerStale(t *testing.T) {
	r := &fakeReader{}
	r.add(1, newState())
	r.add(2, newState())
	s := newService(r, atEnd)
	ctx := context.Background()

	if err := s.Answer(ctx, deckID, 1, 0, srs.Good); !errors.Is(err, store.ErrStale) {
		t.Fatalf("answer with no practice running: %v, want ErrStale", err)
	}
	c := mustNext(t, s)
	if err := s.Answer(ctx, deckID, 2, c.Version, srs.Good); !errors.Is(err, store.ErrStale) {
		t.Fatalf("answer for a state that is not current: %v, want ErrStale", err)
	}
	mustAnswer(t, s, c, srs.Good)
	if err := s.Answer(ctx, deckID, c.StateID, c.Version, srs.Good); !errors.Is(err, store.ErrStale) {
		t.Fatalf("second answer with the old version: %v, want ErrStale", err)
	}
	if next := mustNext(t, s); next.Version == c.Version {
		t.Fatalf("version did not change after an answer: %d", next.Version)
	}
}

func TestRealReviewsDoNotReorder(t *testing.T) {
	r := &fakeReader{}
	r.add(1, reviewed(1))
	r.add(2, reviewed(50))
	s := newService(r, atEnd)
	mustNext(t, s)
	r.states[1].Sched = reviewed(0.1) // state 2 is now the weakest
	mustNext(t, s)
	if want := []int64{1, 2}; !slices.Equal(order(s), want) {
		t.Fatalf("order = %v, want %v", order(s), want)
	}
}

func TestAddedCardGoesAfterCurrent(t *testing.T) {
	r := &fakeReader{}
	for i := 1; i <= 3; i++ {
		r.add(int64(i), newState())
	}
	s := newService(r, atEnd)
	mustNext(t, s)
	s.IntN = func(int) int { return 0 }
	r.add(4, reviewed(1))
	c := mustNext(t, s)
	if want := []int64{1, 4, 2, 3}; !slices.Equal(order(s), want) {
		t.Fatalf("order = %v, want %v", order(s), want)
	}
	if c.StateID != 1 || c.Size != 4 {
		t.Fatalf("current = state %d of %d, want 1 of 4", c.StateID, c.Size)
	}
}

func TestDeletedCardsDropOut(t *testing.T) {
	r := &fakeReader{}
	for i := 1; i <= 4; i++ {
		r.add(int64(i), newState())
	}
	s := newService(r, atEnd)
	mustNext(t, s)
	r.remove(1) // the current card
	r.remove(3)
	c := mustNext(t, s)
	if want := []int64{2, 4}; !slices.Equal(order(s), want) {
		t.Fatalf("order = %v, want %v", order(s), want)
	}
	if c.StateID != 2 {
		t.Fatalf("current = state %d, want 2", c.StateID)
	}

	delete(r.cards, 2) // card gone but its state still listed
	if c := mustNext(t, s); c.StateID != 4 {
		t.Fatalf("current = state %d, want 4 once card 2 is gone", c.StateID)
	}
}

func TestEditedCardShowsNewText(t *testing.T) {
	r := &fakeReader{}
	r.add(1, newState())
	s := newService(r, atEnd)
	mustNext(t, s)
	c := r.cards[1]
	c.Front = "edited"
	r.cards[1] = c
	if got := mustNext(t, s); got.Card.Front != "edited" {
		t.Fatalf("front = %q, want the edited text", got.Card.Front)
	}
}

func TestEndThenStartRebuilds(t *testing.T) {
	r := &fakeReader{}
	r.add(1, reviewed(1))
	r.add(2, reviewed(50))
	s := newService(r, atEnd)
	c := mustNext(t, s)
	mustAnswer(t, s, c, srs.Easy) // order now 2, 1
	s.End(deckID)
	if _, ok := s.queues[deckID]; ok {
		t.Fatal("queue still held after End")
	}
	if c := mustNext(t, s); c.StateID != 1 {
		t.Fatalf("after End, current = state %d, want the weakest (1)", c.StateID)
	}
}

func TestEmptyAndUnknownDeck(t *testing.T) {
	s := newService(&fakeReader{}, atEnd)
	if c := mustNext(t, s); !c.Empty {
		t.Fatalf("empty deck: %+v, want Empty", c)
	}
	if _, err := s.Next(context.Background(), 99); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown deck: %v, want ErrNotFound", err)
	}
}

func TestDeletedDeckDropsQueue(t *testing.T) {
	r := &fakeReader{}
	r.add(1, newState())
	s := newService(r, atEnd)
	mustNext(t, s)
	s.queues[99] = &queue{items: []item{{stateID: 1, cardID: 1}}}
	if _, err := s.Next(context.Background(), 99); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted deck: %v, want ErrNotFound", err)
	}
	if _, ok := s.queues[99]; ok {
		t.Fatal("queue of a deleted deck still held")
	}
}

func TestDecksHaveSeparateQueues(t *testing.T) {
	r := &fakeReader{}
	r.add(1, newState())
	s := newService(r, atEnd)
	mustNext(t, s)
	s.End(2)
	if _, ok := s.queues[deckID]; !ok {
		t.Fatal("ending another deck's practice dropped this one")
	}
}
