package store

import (
	"context"
	"fmt"
)

// Served by review_states_deck_state_due (deck_id is its leftmost column).
const qDeckStates = "SELECT " + stateCols + " FROM review_states s WHERE s.deck_id = ? ORDER BY s.id"

// DeckStates returns every review state in a deck, in id order (practice mode).
func (s *Store) DeckStates(ctx context.Context, deckID int64) ([]ReviewState, error) {
	rows, err := s.db.QueryContext(ctx, qDeckStates, deckID)
	if err != nil {
		return nil, fmt.Errorf("deck states: %w", err)
	}
	defer rows.Close()
	out := []ReviewState{}
	for rows.Next() {
		r, err := scanState(rows)
		if err != nil {
			return nil, fmt.Errorf("deck states: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("deck states: %w", err)
	}
	return out, nil
}
