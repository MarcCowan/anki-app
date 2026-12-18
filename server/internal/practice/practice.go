// Package practice is practice mode (docs/plans/2026-12-17-practice-mode.md):
// a queue over every card side in a deck, held in memory, that ratings only
// reorder. It reads the store through Reader, which has no write methods, so
// practice can never change the real schedule or the review history.
package practice

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sync"

	"anki-app/server/internal/clock"
	"anki-app/server/internal/srs"
	"anki-app/server/internal/store"
)

// Reader is the read-only part of the store that practice needs.
type Reader interface {
	GetDeck(ctx context.Context, id int64) (store.Deck, error)
	GetCard(ctx context.Context, id int64) (store.Card, error)
	DeckStates(ctx context.Context, deckID int64) ([]store.ReviewState, error)
}

// AgainGap is how many cards come before a card rated Again comes back.
const AgainGap = 5

// Share of the queue's length a card moves back for Hard and Good. Easy goes to the end.
const (
	hardShare = 0.20
	goodShare = 0.75
)

// Service holds one practice queue per deck. Queues live until End or a restart.
type Service struct {
	Store Reader
	Clock clock.Clock
	IntN  func(n int) int // random int in [0, n); nil means math/rand/v2

	mu     sync.Mutex
	queues map[int64]*queue
}

type queue struct {
	items   []item // items[0] is the current card side
	version int64  // changes on every answer
}

type item struct {
	stateID, cardID int64
	reverse         bool
}

// Current is the card side to show, or Empty if the deck has none.
type Current struct {
	Empty   bool
	StateID int64
	Reverse bool // show the back first
	Card    store.Card
	Version int64
	Size    int // card sides in the queue
}

// Next returns the deck's current practice card, starting a practice if none
// is running. store.ErrNotFound if there is no such deck.
func (s *Service) Next(ctx context.Context, deckID int64) (Current, error) {
	if _, err := s.Store.GetDeck(ctx, deckID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.End(deckID) // the deck was deleted: drop its queue
		}
		return Current{}, err
	}
	states, err := s.Store.DeckStates(ctx, deckID)
	if err != nil {
		return Current{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queues == nil {
		s.queues = map[int64]*queue{}
	}
	q, ok := s.queues[deckID]
	if !ok {
		q = &queue{items: s.build(states)}
		s.queues[deckID] = q
	} else {
		s.sync(q, states)
	}
	for len(q.items) > 0 {
		head := q.items[0]
		card, err := s.Store.GetCard(ctx, head.cardID)
		if errors.Is(err, store.ErrNotFound) {
			q.items = q.items[1:] // deleted since DeckStates was read
			continue
		}
		if err != nil {
			return Current{}, err
		}
		return Current{StateID: head.stateID, Reverse: head.reverse, Card: card, Version: q.version, Size: len(q.items)}, nil
	}
	return Current{Empty: true}, nil
}

// Answer moves the current card back by rating r. store.ErrStale if no
// practice is running, stateID is not the current card, or version is old.
func (s *Service) Answer(_ context.Context, deckID, stateID, version int64, r srs.Rating) error {
	if r < srs.Again || r > srs.Easy {
		return fmt.Errorf("practice: invalid rating %d", r)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.queues[deckID]
	if !ok || len(q.items) == 0 || q.items[0].stateID != stateID || q.version != version {
		return fmt.Errorf("practice answer state %d: %w", stateID, store.ErrStale)
	}
	cur, rest := q.items[0], q.items[1:]
	at := min(gap(r, len(q.items)), len(rest))
	q.items = slices.Insert(slices.Clone(rest), at, cur)
	q.version++
	return nil
}

// End drops the deck's practice queue.
func (s *Service) End(deckID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.queues, deckID)
}

// gap is how many cards come before an answered card shows again, for a queue of n.
func gap(r srs.Rating, n int) int {
	switch r {
	case srs.Again:
		return AgainGap
	case srs.Hard:
		return max(1, int(math.Round(hardShare*float64(n))))
	case srs.Good:
		return max(1, int(math.Round(goodShare*float64(n))))
	default:
		return n
	}
}

// build orders studied sides weakest first, then inserts New sides at random positions.
func (s *Service) build(states []store.ReviewState) []item {
	now := s.Clock.Now()
	type ranked struct {
		item
		r float64
	}
	var studied []ranked
	var fresh []item
	for _, st := range states {
		it := item{stateID: st.ID, cardID: st.CardID, reverse: st.Reverse}
		if st.Sched.State == srs.New {
			fresh = append(fresh, it)
			continue
		}
		r, err := srs.Retrievability(st.Sched, now)
		if err != nil {
			r = 0 // an unreadable state is treated as forgotten, so it comes first
		}
		studied = append(studied, ranked{it, r})
	}
	slices.SortStableFunc(studied, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.r, b.r), cmp.Compare(a.stateID, b.stateID))
	})
	items := make([]item, 0, len(states))
	for _, r := range studied {
		items = append(items, r.item)
	}
	for _, it := range fresh {
		items = slices.Insert(items, s.intN(len(items)+1), it)
	}
	return items
}

// sync drops sides no longer in the deck and inserts new ones at random
// positions after the current card. The existing order is kept.
func (s *Service) sync(q *queue, states []store.ReviewState) {
	inDeck := make(map[int64]bool, len(states))
	for _, st := range states {
		inDeck[st.ID] = true
	}
	q.items = slices.DeleteFunc(q.items, func(it item) bool { return !inDeck[it.stateID] })
	held := make(map[int64]bool, len(q.items))
	for _, it := range q.items {
		held[it.stateID] = true
	}
	for _, st := range states {
		if held[st.ID] {
			continue
		}
		it := item{stateID: st.ID, cardID: st.CardID, reverse: st.Reverse}
		at := 0
		if len(q.items) > 0 {
			at = 1 + s.intN(len(q.items))
		}
		q.items = slices.Insert(q.items, at, it)
	}
}

func (s *Service) intN(n int) int {
	if s.IntN != nil {
		return s.IntN(n)
	}
	return rand.IntN(n)
}
