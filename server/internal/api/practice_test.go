package api

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

type practiceJSON struct {
	Empty   bool      `json:"empty"`
	Card    *cardJSON `json:"card"`
	StateID int64     `json:"stateId"`
	Reverse bool      `json:"reverse"`
	Version int64     `json:"version"`
	Size    int       `json:"size"`
}

func practiceNext(t *testing.T, s *testServer) practiceJSON {
	t.Helper()
	w := s.do("GET", "/api/decks/1/practice", "")
	expectStatus(t, w, 200)
	return decode[practiceJSON](t, w)
}

func answerBody(p practiceJSON, rating int) string {
	return fmt.Sprintf(`{"stateId":%d,"version":%d,"rating":%d}`, p.StateID, p.Version, rating)
}

func TestPracticeNextAndAnswer(t *testing.T) {
	s := newServer(t)
	seedCard(t, s)
	expectStatus(t, s.do("POST", "/api/decks/1/cards", cardBody("Q2", "A2")), 201)

	p := practiceNext(t, s)
	if p.Empty || p.Card == nil || p.StateID == 0 || p.Size != 2 {
		t.Fatalf("practice = %+v", p)
	}
	expectStatus(t, s.do("POST", "/api/decks/1/practice/answer", answerBody(p, 4)), 204)
	expectError(t, s.do("POST", "/api/decks/1/practice/answer", answerBody(p, 4)), 409, "stale")
	if q := practiceNext(t, s); q.StateID == p.StateID || q.Version == p.Version {
		t.Fatalf("after Easy, practice = %+v, want the other card and a new version", q)
	}

	expectStatus(t, s.do("DELETE", "/api/decks/1/practice", ""), 204)
	expectError(t, s.do("POST", "/api/decks/1/practice/answer", answerBody(p, 3)), 409, "stale")
}

func TestPracticeEmptyAndUnknownDeck(t *testing.T) {
	s := newServer(t)
	expectStatus(t, s.do("POST", "/api/decks", `{"name":"Empty"}`), 201)
	if p := practiceNext(t, s); !p.Empty || p.Card != nil {
		t.Fatalf("empty deck practice = %+v", p)
	}
	expectError(t, s.do("GET", "/api/decks/9/practice", ""), 404, "not_found")
	expectError(t, s.do("GET", "/api/decks/x/practice", ""), 400, "invalid_input")
}

func TestPracticeAnswerValidation(t *testing.T) {
	s := newServer(t)
	seedCard(t, s)
	p := practiceNext(t, s)
	for _, body := range []string{
		fmt.Sprintf(`{"stateId":%d,"version":%d,"rating":0}`, p.StateID, p.Version),
		fmt.Sprintf(`{"stateId":%d,"version":%d,"rating":5}`, p.StateID, p.Version),
		fmt.Sprintf(`{"stateId":%d,"version":%d}`, p.StateID, p.Version),
		fmt.Sprintf(`{"version":%d,"rating":3}`, p.Version),
		fmt.Sprintf(`{"stateId":0,"version":%d,"rating":3}`, p.Version),
		fmt.Sprintf(`{"stateId":%d,"rating":3}`, p.StateID),
		fmt.Sprintf(`{"stateId":%d,"version":-1,"rating":3}`, p.StateID),
	} {
		expectError(t, s.do("POST", "/api/decks/1/practice/answer", body), 400, "invalid_input")
	}
}

func TestPracticeNeedsSameOrigin(t *testing.T) {
	s := newServer(t)
	seedCard(t, s)
	p := practiceNext(t, s)
	cross := map[string]string{"Sec-Fetch-Site": "cross-site"}
	if w := s.do("POST", "/api/decks/1/practice/answer", answerBody(p, 3), cross); w.Code != 403 {
		t.Fatalf("cross-site answer status = %d, want 403", w.Code)
	}
	if w := s.do("DELETE", "/api/decks/1/practice", "", cross); w.Code != 403 {
		t.Fatalf("cross-site end status = %d, want 403", w.Code)
	}
}

// Practice must never change the real schedule or the review history.
func TestPracticeLeavesScheduleUnchanged(t *testing.T) {
	s := newServer(t)
	seedCard(t, s)
	for i := 2; i <= 4; i++ {
		expectStatus(t, s.do("POST", "/api/decks/1/cards", cardBody(fmt.Sprintf("Q%d", i), "A")), 201)
	}
	// One card really studied, so the deck mixes New and Learning states.
	expectStatus(t, s.do("POST", "/api/states/1/review", `{"rating":3,"expectedReps":0,"durationMs":0}`), 200)

	ctx := context.Background()
	statesBefore, err := s.store.DeckStates(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	cardsBefore, err := s.store.ListCards(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	nextBefore := s.do("GET", "/api/decks/1/next", "").Body.String()

	for i := range 40 {
		p := practiceNext(t, s)
		expectStatus(t, s.do("POST", "/api/decks/1/practice/answer", answerBody(p, i%4+1)), 204)
		s.clock.Advance(30 * time.Second)
	}
	expectStatus(t, s.do("DELETE", "/api/decks/1/practice", ""), 204)

	statesAfter, err := s.store.DeckStates(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	cardsAfter, err := s.store.ListCards(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(statesBefore, statesAfter) {
		t.Fatalf("review states changed:\nbefore %+v\nafter  %+v", statesBefore, statesAfter)
	}
	if !reflect.DeepEqual(cardsBefore, cardsAfter) {
		t.Fatalf("cards changed:\nbefore %+v\nafter  %+v", cardsBefore, cardsAfter)
	}
	s.clock.Advance(-40 * 30 * time.Second)
	if after := s.do("GET", "/api/decks/1/next", "").Body.String(); after != nextBefore {
		t.Fatalf("study queue changed:\nbefore %s\nafter  %s", nextBefore, after)
	}
}
