import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import type { PracticeCard } from '../api/types'
import { card, makeApiMock } from '../test/mockApi'
import { PracticePage } from './PracticePage'

const mockApi = vi.hoisted(() => ({ current: null as unknown as ReturnType<typeof makeApiMock> }))
vi.mock('../api/client', async (importOriginal) => {
  const orig = await importOriginal<typeof import('../api/client')>()
  return { ...orig, get api() { return mockApi.current } }
})

/** A state's id is its card's id + 100. */
function practiceCard(id: number, front: string, version = 0, reverse = false): PracticeCard {
  return { empty: false, card: card({ id, front, back: `back of ${front}` }), stateId: id + 100, reverse, version, size: 94 }
}

beforeEach(() => {
  mockApi.current = makeApiMock()
})

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/decks/1/practice']}>
      <Routes>
        <Route path="/decks/:id/practice" element={<PracticePage />} />
        <Route path="/decks/:id" element={<p>Deck page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('PracticePage', () => {
  it('says ratings do not change the schedule, and shows buttons without intervals', async () => {
    mockApi.current.practiceNext.mockResolvedValue(practiceCard(7, 'Q seven'))
    renderPage()
    expect(await screen.findByText('Q seven')).toBeInTheDocument()
    expect(screen.getByText(/Practice: ratings don’t change your schedule/)).toBeInTheDocument()
    expect(screen.getByText('94 cards in this practice')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Show answer' }))
    expect(screen.getByText('back of Q seven')).toBeInTheDocument()
    for (const name of ['Again', 'Hard', 'Good', 'Easy']) {
      expect(screen.getByRole('button', { name })).toBeInTheDocument()
    }
  })

  it('space reveals then rates Good, sending the state and version, then loads the next card', async () => {
    mockApi.current.practiceNext
      .mockResolvedValueOnce(practiceCard(7, 'Q seven', 4))
      .mockResolvedValue(practiceCard(8, 'Q eight', 5))
    mockApi.current.practiceAnswer.mockResolvedValue(undefined)
    renderPage()
    await screen.findByText('Q seven')
    await userEvent.keyboard(' ')
    expect(screen.getByText('back of Q seven')).toBeInTheDocument()
    await userEvent.keyboard(' ')
    expect(mockApi.current.practiceAnswer).toHaveBeenCalledWith(1, { stateId: 107, version: 4, rating: 3 })
    expect(await screen.findByText('Q eight')).toBeInTheDocument()
  })

  it('number keys rate only once the answer is shown', async () => {
    mockApi.current.practiceNext.mockResolvedValue(practiceCard(7, 'Q'))
    mockApi.current.practiceAnswer.mockResolvedValue(undefined)
    renderPage()
    await screen.findByText('Q')
    await userEvent.keyboard('1')
    expect(mockApi.current.practiceAnswer).not.toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: 'Show answer' }))
    await userEvent.keyboard('1')
    expect(mockApi.current.practiceAnswer).toHaveBeenCalledWith(1, { stateId: 107, version: 0, rating: 1 })
  })

  it('a reverse card asks the back first', async () => {
    mockApi.current.practiceNext.mockResolvedValue(practiceCard(7, 'Q seven', 0, true))
    renderPage()
    expect(await screen.findByText('back of Q seven')).toBeInTheDocument()
    expect(screen.queryByText('Q seven')).toBeNull()
    expect(screen.getByText('Reverse: back → front')).toBeInTheDocument()
  })

  it('ignores a double press while an answer is in flight', async () => {
    mockApi.current.practiceNext.mockResolvedValue(practiceCard(7, 'Q'))
    let resolve: () => void = () => {}
    mockApi.current.practiceAnswer.mockReturnValue(new Promise<void>((r) => (resolve = r)))
    renderPage()
    await userEvent.click(await screen.findByRole('button', { name: 'Show answer' }))
    await userEvent.keyboard('33')
    expect(mockApi.current.practiceAnswer).toHaveBeenCalledTimes(1)
    await act(async () => resolve())
  })

  it('reloads quietly on 409 (answered on another device)', async () => {
    mockApi.current.practiceNext.mockResolvedValueOnce(practiceCard(7, 'Q')).mockResolvedValue(practiceCard(9, 'Q nine'))
    mockApi.current.practiceAnswer.mockRejectedValue(new ApiError(409, 'stale', 'stale'))
    renderPage()
    await userEvent.click(await screen.findByRole('button', { name: 'Show answer' }))
    await userEvent.keyboard('3')
    expect(await screen.findByText('Q nine')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('shows other errors with retry', async () => {
    mockApi.current.practiceNext
      .mockRejectedValueOnce(new ApiError(500, 'internal', 'internal error'))
      .mockResolvedValue(practiceCard(7, 'Q'))
    renderPage()
    expect(await screen.findByRole('alert')).toHaveTextContent('internal error')
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('Q')).toBeInTheDocument()
  })

  it('End practice ends it on the server and goes back to the deck', async () => {
    mockApi.current.practiceNext.mockResolvedValue(practiceCard(7, 'Q'))
    mockApi.current.practiceEnd.mockResolvedValue(undefined)
    renderPage()
    await screen.findByText('Q')
    await userEvent.click(screen.getByRole('button', { name: 'End practice' }))
    expect(mockApi.current.practiceEnd).toHaveBeenCalledWith(1)
    expect(await screen.findByText('Deck page')).toBeInTheDocument()
  })

  it('says so when the deck has no cards', async () => {
    mockApi.current.practiceNext.mockResolvedValue({ empty: true })
    renderPage()
    expect(await screen.findByText('No cards to practise')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to deck' })).toHaveAttribute('href', '/decks/1')
  })
})
