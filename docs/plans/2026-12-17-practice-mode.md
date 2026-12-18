# Practice mode: review any card, any time, without touching the schedule

Status: **reviewed** 2026-12-17

Normal study (spec §5.1) shows only cards that are due, then says "done for now". Before an exam or interview you
may want to keep going through a whole deck. Practice mode does that: a separate queue over every card in a deck,
whose ratings only reorder that queue. The real FSRS schedule and the review history are never written.

## Decisions

| Decision | Choice |
|---|---|
| Where the queue lives | Server memory, one queue per deck, so every device shares it. A restart or deploy drops it; the next Practice builds a fresh one. No table, no migration. |
| Starting order | Studied card sides, weakest first: lowest FSRS retrievability (probability of recall now), ties by id. Never-studied (New) sides are inserted at random positions. Both directions of a two-sided card are in the queue; there is no burying. |
| After a rating | With N = the queue's length, the answered side moves back: **Again** 5 places, **Hard** 20% of N (at least 1), **Good** 75% of N, **Easy** to the end. Never past the end. |
| While a practice runs | The order is fixed. Real reviews don't reorder it. A card added to the deck goes in at a random position after the current one; a deleted card (or removed reverse) drops out; an edited card shows its new text in the same place. |
| How it ends | An **End practice** button, or a server restart. No timeout. |
| Which decks | Every deck gets a Practice button. Practice can't change any schedule, so there is nothing to limit. |
| Undo | None. A practice rating only moves a card in a list. |

## Keeping it away from the real schedule

- `internal/practice` is its own package. It sees the store only through a small interface with read methods
  (`GetDeck`, `GetCard`, `DeckStates`), so it cannot call `ApplyReview`, `UndoLatestReview` or any other write.
- Its own endpoints. Practice never calls `/review` or `/undo`, and the study service is unchanged.
- An API test answers practice cards many times, then checks that every review state is exactly as before.
- Retrievability is computed in `internal/srs` (still the only package that imports go-fsrs).

## API

| Method & path | Body → Response |
|---|---|
| `GET /api/decks/{id}/practice` | Starts the deck's practice if none is running. → `{empty: false, card, stateId, reverse, version, size}` or `{empty: true}` |
| `POST /api/decks/{id}/practice/answer` | `{stateId, version, rating: 1..4}` → 204. 409 `stale` if `stateId` is not the current card or `version` is old (another device answered first, or the server restarted). |
| `DELETE /api/decks/{id}/practice` | Ends the practice → 204 |

The routes are on the main handler only, not the public Claude listener, behind the usual Host, Origin, JSON and
auth checks. The MCP tools are unchanged.

## UI

- A **Practice** button next to Study on the deck list and the deck page.
- `/decks/:id/practice`: the study card view with a "Practice: ratings don't change your schedule" line, rating
  buttons without intervals, the same keys (Space, 1–4), and **End practice**.
- The help page gets a short Practice section.

## Tests

- `srs`: retrievability is 0 for New and falls as time passes.
- `store`: `DeckStates` returns every state in the deck; `EXPLAIN QUERY PLAN` uses `review_states_deck_state_due`.
- `practice`, with a fake clock and a fixed random source: starting order, the four moves, added and deleted
  cards, version checks, End.
- `api`: the endpoints, input validation, 409s, and the schedule-unchanged check.
- `web`: the practice reducer and page; Playwright on the deck list and practice page at iPhone and desktop sizes.
