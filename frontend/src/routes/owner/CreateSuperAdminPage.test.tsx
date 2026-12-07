import { fireEvent, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

const errorsShown = () => [...document.querySelectorAll('[aria-invalid="true"], .text-brand-light')].map((el) => el.textContent).filter(Boolean)

describe('Create super admin', () => {
  it('refuses the same bad input with the same messages as Create admin', async () => {
    const bad = (page: 'sa' | 'admin') => {
      fireEvent.change(screen.getByLabelText('Mobile (signs in with this)'), { target: { value: '1234' } })
      fireEvent.change(screen.getByDisplayValue(/^[A-Z][a-z]+-\d{4}-[A-Z][a-z]+$/), { target: { value: 'short' } })
      fireEvent.click(screen.getByRole('button', { name: page === 'sa' ? 'Create super admin' : /^Create admin and send/ }))
    }
    const admin = renderOffice('SA-01', '/super-admin/admins/new')
    await screen.findByText('Shop address')
    fireEvent.change(screen.getByLabelText('Admin name'), { target: { value: '' } })
    bad('admin')
    const adminErrors = errorsShown()
    admin.unmount()

    renderOffice('OWNER', '/owner/network/new')
    await screen.findByLabelText('Super admin name')
    bad('sa')
    const saErrors = errorsShown()

    for (const message of ['Enter your 8-digit mobile number', 'Fill this in.']) {
      expect(adminErrors.some((e) => e?.includes(message)), `admin: ${message}`).toBe(true)
      expect(saErrors.some((e) => e?.includes(message)), `super admin: ${message}`).toBe(true)
    }
  })

  it('posts the new super admin with an Idempotency-Key and shows its ID', async () => {
    let key: string | null = null
    let body: unknown
    server.use(
      http.post('/api/office/super-admins', async ({ request }) => {
        key = request.headers.get('Idempotency-Key')
        body = await request.json()
        return HttpResponse.json({ id: 'SA-04', balanceMillimes: 1_850_000_000 }, { status: 201 })
      }),
    )
    renderOffice('OWNER', '/owner/network/new')
    fireEvent.change(await screen.findByLabelText('Super admin name'), { target: { value: 'Cap Bon' } })
    fireEvent.change(screen.getByLabelText('Region'), { target: { value: 'Nabeul' } })
    fireEvent.change(screen.getByLabelText('Mobile (signs in with this)'), { target: { value: '28 000 888' } })
    fireEvent.change(screen.getByLabelText(/^Opening funds/), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create super admin' }))
    expect(await screen.findByText('SA-04 · Cap Bon created')).toBeTruthy()
    expect(key).toMatch(/^[0-9a-f-]{36}$/)
    expect(body).toMatchObject({ name: 'Cap Bon', region: 'Nabeul', mobile: '28 000 888', openingFundsMillimes: 1_000_000 })
  })
})
