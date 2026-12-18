import { describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import type { PracticeCard } from '../api/types'
import { card } from '../test/mockApi'
import { practiceReducer } from './practiceReducer'

const p: PracticeCard = { empty: false, card: card({ id: 7 }), stateId: 107, reverse: false, version: 3, size: 10 }

describe('practiceReducer', () => {
  it('shows the front of a loaded card, then the back on reveal', () => {
    const front = practiceReducer({ kind: 'loading' }, { type: 'loaded', res: p })
    expect(front).toEqual({ kind: 'front', item: p })
    expect(practiceReducer(front, { type: 'reveal' })).toEqual({ kind: 'back', item: p })
  })

  it('goes to empty when the deck has no cards', () => {
    expect(practiceReducer({ kind: 'loading' }, { type: 'loaded', res: { empty: true } })).toEqual({ kind: 'empty' })
  })

  it('ignores reveal unless the front is shown', () => {
    const back = { kind: 'back' as const, item: p }
    expect(practiceReducer(back, { type: 'reveal' })).toBe(back)
    expect(practiceReducer({ kind: 'loading' }, { type: 'reveal' })).toEqual({ kind: 'loading' })
  })

  it('loads after an answer and shows errors', () => {
    expect(practiceReducer({ kind: 'back', item: p }, { type: 'answered' })).toEqual({ kind: 'loading' })
    const err = new ApiError(500, 'internal', 'internal error')
    expect(practiceReducer({ kind: 'back', item: p }, { type: 'failed', error: err })).toEqual({
      kind: 'error',
      message: 'internal error',
    })
  })
})
