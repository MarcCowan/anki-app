import type { ApiError } from '../api/client'
import type { PracticeCard, PracticeResponse } from '../api/types'

export type PracticeState =
  | { kind: 'loading' }
  | { kind: 'front'; item: PracticeCard }
  | { kind: 'back'; item: PracticeCard }
  | { kind: 'empty' }
  | { kind: 'error'; message: string }

export type PracticeEvent =
  | { type: 'loaded'; res: PracticeResponse }
  | { type: 'reveal' }
  | { type: 'answered' }
  | { type: 'failed'; error: ApiError }

export function practiceReducer(s: PracticeState, e: PracticeEvent): PracticeState {
  switch (e.type) {
    case 'loaded':
      return e.res.empty ? { kind: 'empty' } : { kind: 'front', item: e.res }
    case 'reveal':
      return s.kind === 'front' ? { ...s, kind: 'back' } : s
    case 'answered':
      return { kind: 'loading' }
    case 'failed':
      return {
        kind: 'error',
        message: e.error.message || 'Something went wrong',
      }
  }
}
