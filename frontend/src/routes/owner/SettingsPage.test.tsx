import { fireEvent, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

describe('owner Settings', () => {
  it('shows the placeholders the API reports and saves the edited document', async () => {
    let saved: { cashback: { rateBP: number | null; payoutAt: string | null }; counters: { codeValidHours: number | null } } | undefined
    server.use(
      http.put('/api/office/settings', async ({ request }) => {
        saved = (await request.json()) as typeof saved
        return HttpResponse.json({ ...examples['PUT /office/settings'].body, settings: saved })
      }),
    )
    renderOffice('OWNER', '/owner/settings')
    const rate = await screen.findByLabelText('Rate', {}, { timeout: 5000 })
    expect(rate).toHaveValue('10')
    expect(screen.getByLabelText('Paid at')).toHaveAttribute('placeholder', '[TIME]')

    fireEvent.change(rate, { target: { value: '12' } })
    fireEvent.change(screen.getByLabelText('Paid at'), { target: { value: '09:00' } })
    fireEvent.change(screen.getByLabelText('Cash-out codes valid for'), { target: { value: '24' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('Settings saved')).toBeTruthy()
    expect(saved?.cashback).toMatchObject({ rateBP: 1200, payoutAt: '09:00' })
    expect(saved?.counters.codeValidHours).toBe(24)
  })

  it('saves the betting limits, the SMS limit and the password reset mode', async () => {
    let saved: Record<string, unknown> | undefined
    server.use(
      http.put('/api/office/settings', async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>
        return HttpResponse.json({ ...examples['PUT /office/settings'].body, settings: saved })
      }),
    )
    renderOffice('OWNER', '/owner/settings')
    const type = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })
    await screen.findByLabelText('Maximum stake per bet', {}, { timeout: 5000 })
    type('Maximum stake per bet', '500.5')
    type('Maximum payout per bet', '50,000')
    type('Live bet delay', '5')
    type('Cash-out margin', '2.5')
    type('SMS per mobile per day', '10')
    fireEvent.click(screen.getByRole('radio', { name: /Text a new password at once/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('Settings saved')).toBeTruthy()
    expect(saved).toMatchObject({
      betting: { maxStakeMillimes: 500_500, maxPayoutMillimes: 50_000_000, liveDelaySeconds: 5, cashOutMarginBP: 250 },
      sms: { perMobilePerDay: 10, perIpPerDay: 1000 },
      passwordReset: { mode: 'auto' },
    })
  })

  // An empty limit means no limit, so a typo must be refused, not saved as empty.
  it.each([
    ['Maximum stake per bet', 'betting.maxStakeMillimes'],
    ['Cash-out per player per day', 'counters.dailyCashOutLimitMillimes'],
    ['Cash-out codes valid for', 'counters.codeValidHours'],
    ['Rate', 'cashback.rateBP'],
  ])('sends a typo in "%s" as a value the API refuses, and shows the error on that field', async (label, path) => {
    const [section = '', name = ''] = path.split('.')
    let value: unknown
    server.use(
      http.put('/api/office/settings', async ({ request }) => {
        value = ((await request.json()) as Record<string, Record<string, unknown>>)[section]?.[name]
        return HttpResponse.json(
          { code: 'VALIDATION', message: 'Check the highlighted fields.', details: { fields: { [path]: 'common.validation.range' } } },
          { status: 400 },
        )
      }),
    )
    renderOffice('OWNER', '/owner/settings')
    const field = await screen.findByLabelText(label, {}, { timeout: 5000 })
    fireEvent.change(field, { target: { value: '5oo' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('That value is outside the allowed range')).toBeTruthy()
    expect(field).toBeInvalid()
    expect(screen.getByLabelText('Maximum payout per bet')).toBeValid()
    expect(value).toBeLessThan(0)
  })

  it('states the cashback rule instead of offering choices the API does not have', async () => {
    renderOffice('OWNER', '/owner/settings')
    expect(await screen.findByText(/net losses \(stakes minus wins\)\. Skipped if the player withdrew/, {}, { timeout: 5000 })).toBeTruthy()
    expect(screen.queryByLabelText('Calculated on')).toBeNull()
    expect(screen.queryByLabelText(/Skip if the player withdrew/)).toBeNull()
  })
})
