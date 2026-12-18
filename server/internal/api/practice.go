package api

import (
	"net/http"

	"anki-app/server/internal/srs"
)

// Practice mode (docs/plans/2026-12-17-practice-mode.md). These routes never
// touch the real schedule: they call only the practice service.
func (s *server) routesPractice(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/decks/{id}/practice", s.practiceNext)
	mux.HandleFunc("POST /api/decks/{id}/practice/answer", s.practiceAnswer)
	mux.HandleFunc("DELETE /api/decks/{id}/practice", s.practiceEnd)
}

type practiceDTO struct {
	Empty   bool     `json:"empty"`
	Card    *cardDTO `json:"card,omitempty"`
	StateID int64    `json:"stateId,omitempty"`
	Reverse bool     `json:"reverse"` // show the back first
	Version int64    `json:"version"`
	Size    int      `json:"size"`
}

func (s *server) practiceNext(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cur, err := s.Practice.Next(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if cur.Empty {
		writeJSON(w, http.StatusOK, practiceDTO{Empty: true})
		return
	}
	card := toCardDTO(cur.Card)
	writeJSON(w, http.StatusOK, practiceDTO{
		Card: &card, StateID: cur.StateID, Reverse: cur.Reverse, Version: cur.Version, Size: cur.Size,
	})
}

func (s *server) practiceAnswer(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		StateID *int64 `json:"stateId"`
		Version *int64 `json:"version"`
		Rating  *int   `json:"rating"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case in.StateID == nil || *in.StateID <= 0:
		err = invalidf("stateId must be a positive integer")
	case in.Version == nil || *in.Version < 0:
		err = invalidf("version is required and must not be negative")
	case in.Rating == nil || *in.Rating < 1 || *in.Rating > 4:
		err = invalidf("rating must be 1, 2, 3 or 4")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Practice.Answer(r.Context(), id, *in.StateID, *in.Version, srs.Rating(*in.Rating)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) practiceEnd(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.Practice.End(id)
	w.WriteHeader(http.StatusNoContent)
}
