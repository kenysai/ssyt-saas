import { describe, expect, it } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ThemeProvider } from '@mui/material'
import theme from '@/theme/theme'
import { ToastProvider } from './ToastProvider'
import { useToast } from './useToast'

function Page() {
  const toast = useToast()
  return (
    <>
      <button onClick={() => toast.error('message one')}>raise one</button>
      <button onClick={() => toast.error('message two')}>raise two</button>
    </>
  )
}
const show = () => render(<ThemeProvider theme={theme}><ToastProvider><Page /></ToastProvider></ThemeProvider>)

describe('ToastProvider', () => {
  it('keeps a message on screen when the user clicks somewhere else, so a toast raised by a click is not dismissed by that same click', async () => {
    show()
    await userEvent.click(screen.getByRole('button', { name: 'raise one' }))
    expect(await screen.findByText('message one')).toBeInTheDocument()

    // the second click raises a new message while the first is open: it must replace it and stay
    await userEvent.click(screen.getByRole('button', { name: 'raise two' }))
    await new Promise((r) => setTimeout(r, 400)) // longer than the Snackbar's exit transition
    expect(screen.getByText('message two')).toBeInTheDocument()
    expect(screen.queryByText('message one')).not.toBeInTheDocument()

    // a click on empty space does not dismiss it either
    await userEvent.click(document.body)
    await new Promise((r) => setTimeout(r, 400))
    expect(screen.getByText('message two')).toBeInTheDocument()
  })

  it('is closed by its own close button', async () => {
    show()
    await userEvent.click(screen.getByRole('button', { name: 'raise one' }))
    await userEvent.click(await screen.findByRole('button', { name: /close/i }))
    await waitFor(() => expect(screen.queryByText('message one')).not.toBeInTheDocument())
  })
})
