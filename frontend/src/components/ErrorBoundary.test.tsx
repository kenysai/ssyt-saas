import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ErrorBoundary } from './ErrorBoundary'

function Bomb({ explode }: { explode: boolean }) {
  if (explode) throw new TypeError('object is not iterable')
  return <p>healthy page</p>
}

beforeEach(() => vi.spyOn(console, 'error').mockImplementation(() => {}))
afterEach(() => vi.restoreAllMocks())

describe('ErrorBoundary', () => {
  it('shows what it was given while nothing fails', () => {
    render(<ErrorBoundary><Bomb explode={false} /></ErrorBoundary>)
    expect(screen.getByText('healthy page')).toBeInTheDocument()
  })

  it('shows a message with a reload button instead of a white screen when the page throws', () => {
    render(<ErrorBoundary><Bomb explode /></ErrorBoundary>)
    expect(screen.getByRole('alert')).toHaveTextContent('页面出错了')
    expect(screen.getByRole('button', { name: '重新加载' })).toBeInTheDocument()
    expect(screen.queryByText('healthy page')).not.toBeInTheDocument()
  })

  it('reloads the page when the button is pressed', async () => {
    const reload = vi.fn()
    vi.stubGlobal('location', { ...window.location, reload })
    render(<ErrorBoundary><Bomb explode /></ErrorBoundary>)
    await userEvent.click(screen.getByRole('button', { name: '重新加载' }))
    expect(reload).toHaveBeenCalledOnce()
    vi.unstubAllGlobals()
  })

  it('shows the next page again when the route changes', async () => {
    function Host() {
      const [path, setPath] = useState('/broken')
      return (
        <>
          <button onClick={() => setPath('/fine')}>go</button>
          <ErrorBoundary resetKey={path}><Bomb explode={path === '/broken'} /></ErrorBoundary>
        </>
      )
    }
    render(<Host />)
    expect(screen.getByRole('alert')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'go' }))
    expect(screen.getByText('healthy page')).toBeInTheDocument()
  })
})
