import { fireEvent, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderOffice } from '@/test/renderOffice'

const fill = (amount: string, code: string) => {
  fireEvent.change(screen.getByLabelText('Amount to add'), { target: { value: amount } })
  fireEvent.change(screen.getByLabelText('Digit 1'), { target: { value: code } })
  fireEvent.click(screen.getByRole('button', { name: /^Add .* to reserve$/ }))
}

describe('owner Add funds', () => {
  it('shows the authenticator error from the API, then the reference of a confirmed addition', async () => {
    renderOffice('OWNER', '/owner/add-funds')
    await screen.findByText('Recent additions')
    // The mock API refuses any code but the demo one with 403 FORBIDDEN, reason TOTP_INVALID, like the server.
    fill('640000', '000000')
    expect(await screen.findByText("That code isn't right.")).toBeTruthy()
    expect(screen.queryByText(/added to your reserve/)).toBeNull()

    fill('640000', '123456')
    expect(await screen.findByText('Recorded in the ledger · TX-90412')).toBeTruthy()
  })
})
