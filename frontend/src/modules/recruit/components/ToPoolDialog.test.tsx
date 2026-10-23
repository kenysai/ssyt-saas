import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, interviewApi, type Interview } from '../api'
import { ToPoolDialog } from './ToPoolDialog'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const apiError = (status: number, code: string) => Object.assign(new Error('Request failed'), { response: { status, data: { success: false, error: { code, message: 'server wording' } } } })
const interview = (id: number, result: string) => ({ id, candidate_id: 4, result }) as unknown as Interview

afterEach(() => vi.restoreAllMocks())

const open = () => renderWithProviders(<ToPoolDialog candidate={{ id: 4, name: '张三' }} onClose={vi.fn()} />)

describe('ToPoolDialog', () => {
  it('says how many interviews are still waiting, since they stay on the calendar', async () => {
    vi.spyOn(interviewApi, 'list').mockResolvedValue(ok([interview(1, '待面试'), interview(2, '待面试'), interview(3, '通过')]))
    open()
    expect(await screen.findByText(/还有 2 场待面试/)).toBeInTheDocument()
  })

  it('says nothing of interviews when none is waiting, or when they cannot be read (it is only a hint)', async () => {
    vi.spyOn(interviewApi, 'list').mockResolvedValue(ok([interview(3, '通过')]))
    const { unmount } = open()
    await waitFor(() => expect(interviewApi.list).toHaveBeenCalled())
    expect(screen.queryByText(/待面试/)).not.toBeInTheDocument()
    unmount()

    vi.mocked(interviewApi.list).mockRejectedValue(apiError(500, 'INTERNAL_ERROR'))
    open()
    await waitFor(() => expect(interviewApi.list).toHaveBeenCalledTimes(2))
    expect(screen.queryByText(/待面试/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '存入储备库' })).toBeEnabled()
  })

  it('words the refusal of the server for somebody who is waiting to join or has joined, by its code', async () => {
    vi.spyOn(interviewApi, 'list').mockResolvedValue(ok([]))
    vi.spyOn(candidateApi, 'toPool').mockRejectedValue(apiError(409, 'RECRUIT_POOL_STATUS_BLOCKED'))
    open()
    await userEvent.click(await screen.findByRole('button', { name: '存入储备库' }))
    expect(await screen.findByText('已进入待入职或已入职的候选人不能存入储备人才库，储备库中的候选人也不能改为待入职或已入职')).toBeInTheDocument()
    expect(screen.queryByText('server wording')).not.toBeInTheDocument()
  })
})
