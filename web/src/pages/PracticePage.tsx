import { useCallback, useEffect, useReducer, useRef } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { api } from '../api/client'
import type { Rating } from '../api/types'
import { ErrorBanner } from '../components/ErrorBanner'
import { Loading } from '../components/Loading'
import { Markdown } from '../components/Markdown'
import { toApiError } from '../hooks/useAsync'
import { practiceReducer } from '../study/practiceReducer'
import { faces, shouldReloadAfterError } from '../study/studyReducer'
import '../styles/study.css'

const RATINGS: { rating: Rating; key: string; label: string }[] = [
  { rating: 1, key: 'again', label: 'Again' },
  { rating: 2, key: 'hard', label: 'Hard' },
  { rating: 3, key: 'good', label: 'Good' },
  { rating: 4, key: 'easy', label: 'Easy' },
]

function isTyping(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)
}

/** Practice mode: every card in the deck, in a server-held queue. Ratings only reorder it. */
export function PracticePage() {
  const deckId = Number(useParams().id)
  const navigate = useNavigate()
  const [state, dispatch] = useReducer(practiceReducer, { kind: 'loading' })
  const busy = useRef(false)

  const load = useCallback(async () => {
    try {
      dispatch({ type: 'loaded', res: await api.practiceNext(deckId) })
    } catch (e) {
      dispatch({ type: 'failed', error: toApiError(e) })
    }
  }, [deckId])

  useEffect(() => {
    void load()
  }, [load])

  const rate = useCallback(
    async (rating: Rating) => {
      if (state.kind !== 'back' || busy.current) return
      busy.current = true
      const { stateId, version } = state.item
      try {
        await api.practiceAnswer(deckId, { stateId, version, rating })
        dispatch({ type: 'answered' })
        await load()
      } catch (e) {
        const err = toApiError(e)
        if (shouldReloadAfterError(err)) await load()
        else dispatch({ type: 'failed', error: err })
      } finally {
        busy.current = false
      }
    },
    [state, deckId, load],
  )

  const end = useCallback(async () => {
    if (busy.current) return
    busy.current = true
    try {
      await api.practiceEnd(deckId)
      void navigate(`/decks/${deckId}`)
    } catch (e) {
      dispatch({ type: 'failed', error: toApiError(e) })
    } finally {
      busy.current = false
    }
  }, [deckId, navigate])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey || isTyping(e.target)) return
      if (e.key === ' ') {
        if (state.kind === 'front' || state.kind === 'back') e.preventDefault()
        if (state.kind === 'front') dispatch({ type: 'reveal' })
        else if (state.kind === 'back') void rate(3)
      } else if (['1', '2', '3', '4'].includes(e.key)) {
        void rate(Number(e.key) as Rating)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [state, rate])

  const item = state.kind === 'front' || state.kind === 'back' ? state.item : null

  return (
    <div className="page study-page">
      <div className="study-head">
        <Link to={`/decks/${deckId}`} className="button button-quiet">
          Back to deck
        </Link>
        {item && <span className="muted">{item.size} cards in this practice</span>}
        <button type="button" className="button button-quiet" onClick={() => void end()}>
          End practice
        </button>
      </div>
      <p className="practice-note">Practice: ratings don’t change your schedule.</p>

      {state.kind === 'loading' && <Loading />}

      {state.kind === 'error' && <ErrorBanner error={state.message} onRetry={() => void load()} />}

      {state.kind === 'empty' && (
        <div className="study-card study-done">
          <h1>No cards to practise</h1>
          <p>Add cards to this deck first.</p>
        </div>
      )}

      {item && (
        <>
          <article className="study-card" aria-label={item.reverse ? 'Card, reversed' : 'Card'}>
            {item.reverse && <p className="reverse-tag">Reverse: back → front</p>}
            <div className="card-face">
              <Markdown source={faces(item).question} className="card-side" />
            </div>
            {state.kind === 'back' && (
              <div className="card-face card-face-back">
                <Markdown source={faces(item).answer} className="card-side" />
              </div>
            )}
          </article>

          <div className="study-actions">
            {state.kind === 'front' ? (
              <button
                type="button"
                className="button button-primary reveal"
                onClick={() => dispatch({ type: 'reveal' })}
              >
                Show answer
              </button>
            ) : (
              <div className="rate-row">
                {RATINGS.map((r) => (
                  <button
                    key={r.rating}
                    type="button"
                    className={`button rate rate-${r.key}`}
                    onClick={() => void rate(r.rating)}
                  >
                    <span className="rate-name">{r.label}</span>
                  </button>
                ))}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  )
}
