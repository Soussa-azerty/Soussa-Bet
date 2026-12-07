import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { refusalText } from '@/features/office/counter'
import { useAccounts, useOverview, useResetRequests, useSignOut, useStaffReset } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { cn } from '@/shared/lib/cn'
import { makePassword } from '@/shared/lib/password'
import { periodRange } from '@/shared/lib/period'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, ListCard, ListRow } from '@/shared/ui/Card'
import { Checkbox } from '@/shared/ui/Checkbox'
import { ChipGroup } from '@/shared/ui/Choice'
import { SearchField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile } from '@/shared/ui/Stat'
import { input, label } from '@/shared/ui/styles'
import { StatusDot, Tag } from '@/shared/ui/Tag'

type Role = 'super_admin' | 'admin' | 'player'
type Account = {
  id: string
  name: string
  role: Role
  playerId?: string
  reportsTo: string
  device?: { label: string; ip: string }
  lastSignIn?: string
  today?: boolean
}

type Filter = 'all' | 'sa' | 'admin' | 'player'
const filterRole: Record<Exclude<Filter, 'all'>, Role> = { sa: 'super_admin', admin: 'admin', player: 'player' }

/** Who is waiting for a new password; find any account, see its device, and set a new password (passwords are never shown). */
export default function AccountsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const overview = useOverview()
  const list = useAccounts({ role: filter === 'all' ? undefined : filterRole[filter], q: query.trim() || undefined })
  const waiting = useResetRequests().data ?? []
  const reset = useStaffReset()
  const signOutAccount = useSignOut()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [password, setPassword] = useState(() => makePassword())
  const [askOwn, setAskOwn] = useState(false)
  // null until the owner ticks or unticks it: on for an account that asked for a new password (it was promised an SMS).
  const [sendSms, setSendSms] = useState<boolean | null>(null)
  const [tooShort, setTooShort] = useState(false)
  const [failed, setFailed] = useState<string | null>(null)
  const [done, setDone] = useState<{ kind: 'reset'; ref: string } | { kind: 'signedOut' } | null>(null)

  const counts = overview.data
  const totals: Record<Filter, number> = {
    sa: counts?.superAdmins ?? 0,
    admin: counts?.admins ?? 0,
    player: counts?.players ?? 0,
    all: (counts?.superAdmins ?? 0) + (counts?.admins ?? 0) + (counts?.players ?? 0),
  }
  const todayInTunis = (iso: string) => periodRange('today', new Date(iso)).from === periodRange('today').from
  const shown: Account[] = (list.data?.accounts ?? []).map((a) => ({
    id: a.id,
    name: a.role === 'player' ? a.name : `${a.id} · ${a.name}`,
    role: a.role as Role,
    playerId: a.role === 'player' ? a.id : undefined,
    reportsTo: a.reportsTo.role === 'owner' ? 'owner' : `${a.reportsTo.id} · ${a.reportsTo.name}`,
    device: a.device,
    lastSignIn: a.lastSignInAt,
    today: a.lastSignInAt ? todayInTunis(a.lastSignInAt) : false,
  }))
  // A chosen account that a search hides closes the panel: the next one in the list must never take its place.
  const selected = selectedId === null ? shown[0] : shown.find((a) => a.id === selectedId)
  const texting = sendSms ?? waiting.some((r) => r.accountId === selected?.id)
  const when = (a: Account) => (!a.lastSignIn ? '—' : a.today ? t('backOffice.today', { time: f.time(a.lastSignIn) }) : f.dateTime(a.lastSignIn))
  const signOut = (id: string) =>
    signOutAccount.mutate(id, { onSuccess: () => setDone({ kind: 'signedOut' }), onError: (e) => setFailed(t(errorKey(e))) })
  const choose = (id: string) => {
    setSelectedId(id)
    setPassword(makePassword())
    setSendSms(null)
    setTooShort(false)
    setFailed(null)
    setDone(null)
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!selected) return
    if (password.trim().length < 8) {
      setTooShort(true)
      return
    }
    // The answer is about this account and this choice, whatever the lists show once they reload.
    setSelectedId(selected.id)
    setSendSms(texting)
    setFailed(null)
    setDone(null)
    // The API signs the account's devices out with every reset.
    reset.mutate(
      { id: selected.id, newPassword: password, mustChange: askOwn, sendSms: texting },
      { onSuccess: (r) => setDone({ kind: 'reset', ref: r.reference }), onError: (e) => setFailed(refusalText(t, e, selected.name, f.time)) },
    )
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.accounts')}>
        {counts && <BalanceTile label={t('backOffice.ownerReserve')} value={f.money(fromMillimes(counts.balanceMillimes))} />}
      </PageHeader>
      <PageBody>
        {waiting.length > 0 && (
          <ListCard title={`${t('owner.accounts.waiting')} · ${f.count(waiting.length)}`}>
            {/* The five longest waits: the next ones move up as these are done. */}
            {waiting.slice(0, 5).map((r) => (
              <ListRow
                key={r.reference}
                title={r.name}
                meta={`${r.accountId} · ${f.dateTime(r.createdAt)}`}
                value={
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => {
                      // The account may not be on the list's first page: search for it.
                      setFilter('all')
                      setQuery(r.accountId)
                      choose(r.accountId)
                    }}
                  >
                    {t('backOffice.resetPassword')}
                  </Button>
                }
              />
            ))}
          </ListCard>
        )}
        <Card aria-label={t('owner.accounts.ruleTitle')} className="flex flex-wrap items-center gap-x-5 gap-y-3.5 px-5 py-4">
          <span className="flex size-11 shrink-0 items-center justify-center rounded-xl bg-line">
            <Icon name="phone" size={22} />
          </span>
          <div className="flex flex-[1_1_380px] flex-col gap-[3px]">
            <span className="text-17 font-extrabold">{t('owner.accounts.ruleTitle')}</span>
            <span className="text-sm text-zinc-400">{t('owner.accounts.ruleBody')}</span>
          </div>
          <span className="inline-flex items-center gap-2 rounded-full bg-success-tint px-3 py-1.5 text-sm font-bold text-green-400">
            <StatusDot tone="on" />
            {t('owner.accounts.enforced')}
          </span>
        </Card>

        <div className="flex flex-wrap items-start gap-5">
          <section aria-label={t('backOffice.cols.account')} className="flex min-w-0 flex-[999_1_560px] flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <ChipGroup
                label={t('owner.accounts.roleFilter')}
                value={filter}
                onChange={(key) => setFilter(key as Filter)}
                options={[
                  { value: 'all', label: `${t('owner.accounts.filters.all')} ${f.count(totals.all)}` },
                  { value: 'sa', label: `${t('owner.accounts.filters.superAdmins')} ${totals.sa}` },
                  { value: 'admin', label: `${t('owner.accounts.filters.admins')} ${totals.admin}` },
                  { value: 'player', label: `${t('owner.accounts.filters.players')} ${f.count(totals.player)}` },
                ]}
              />
              <SearchField
                className="ms-auto max-w-[300px] flex-[1_1_220px]"
                label={t('owner.accounts.searchLabel')}
                placeholder={t('owner.accounts.searchPlaceholder')}
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
            </div>
            <Card className="overflow-x-auto">
              <table className="data-table min-w-[720px] text-sm">
                <thead>
                  <tr>
                    <th scope="col">{t('backOffice.cols.account')}</th>
                    <th scope="col">{t('backOffice.cols.reportsTo')}</th>
                    <th scope="col">{t('backOffice.cols.signedInOn')}</th>
                    <th scope="col">{t('backOffice.cols.lastSignIn')}</th>
                    <th scope="col">
                      <span className="sr-only">{t('backOffice.cols.actions')}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {shown.map((a) => {
                    const isSelected = a.id === selected?.id
                    return (
                      <tr key={a.id} className={cn(isSelected && 'bg-brand-wash shadow-[inset_3px_0_0_var(--color-brand)] rtl:shadow-[inset_-3px_0_0_var(--color-brand)]')}>
                        <td>
                          {a.role === 'player' ? (
                            <span className="flex flex-col">
                              <span className="text-15 font-bold">{a.name}</span>
                              <span className="text-13 text-zinc-400">{t('owner.accounts.playerId', { id: a.playerId })}</span>
                            </span>
                          ) : (
                            <span className="flex items-center gap-2">
                              <span className="text-15 font-bold">{a.name}</span>
                              <Tag small tone={a.role === 'super_admin' ? 'light' : 'muted'}>
                                {t(`backOffice.roles.${a.role}`)}
                              </Tag>
                            </span>
                          )}
                        </td>
                        <td className="text-zinc-300">{a.reportsTo === 'owner' ? t('backOffice.roles.owner') : a.reportsTo}</td>
                        <td>
                          {a.device ? (
                            <>
                              <span className="block">{a.device.label}</span>
                              <span className="text-13 text-zinc-400">{t('auth.login.ip', { ip: ltr(a.device.ip) })}</span>
                            </>
                          ) : (
                            <span className="text-zinc-400">{t('owner.accounts.noDevice')}</span>
                          )}
                        </td>
                        <td className="text-zinc-300">{when(a)}</td>
                        <td className="whitespace-nowrap text-end">
                          {/* Opens this account in the panel beside the table. */}
                          <Button variant={isSelected ? 'secondary' : 'outline'} size="sm" aria-pressed={isSelected} onClick={() => choose(a.id)}>
                            {t('backOffice.resetPassword')}
                          </Button>
                        </td>
                      </tr>
                    )
                  })}
                  {shown.length === 0 && (
                    <tr>
                      <td colSpan={5} className="text-center text-zinc-400">
                        {t('backOffice.noMatch')}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </Card>
            <span className="text-13 text-zinc-400">{t('owner.accounts.showing', { shown: shown.length, total: f.count(totals[filter]) })}</span>
          </section>

          {selected && (
          <Card aria-labelledby="pw-h" className="min-w-0 flex-[1_1_360px]">
            <form noValidate onSubmit={submit} className="flex flex-col gap-3.5 p-5">
              <div className="flex flex-col gap-1">
                <span className="text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400">
                  {selected.playerId ? t('owner.accounts.playerId', { id: selected.playerId }) : t(`backOffice.roles.${selected.role}`)}
                </span>
                <h2 id="pw-h" className="text-xl font-extrabold">
                  {selected.name}
                </h2>
              </div>
              <div className="flex flex-col gap-1.5 rounded-xl border border-zinc-800 bg-ground px-3.5 py-3">
                <span className="text-xs font-extrabold uppercase tracking-[1.3px] text-zinc-400">{t('owner.accounts.currentDevice')}</span>
                {selected.device ? (
                  <>
                    <span className="text-15 font-bold">
                      {selected.device.label} · {t('auth.login.ip', { ip: ltr(selected.device.ip) })}
                    </span>
                    <span className="text-13 text-zinc-400">
                      {selected.today && selected.lastSignIn ? t('owner.accounts.signedInToday', { time: f.time(selected.lastSignIn) }) : when(selected)}
                    </span>
                    <Button
                      variant="outline"
                      size="sm"
                      className="mt-1 self-start"
                      disabled={signOutAccount.isPending}
                      onClick={() => signOut(selected.id)}
                    >
                      {t('owner.accounts.signOutDevice')}
                    </Button>
                  </>
                ) : (
                  <span className="text-15 text-zinc-400">{t('owner.accounts.noDevice')}</span>
                )}
              </div>
              <div className="h-px bg-zinc-800" />
              <h3 className="text-17 font-extrabold">{t('owner.accounts.setNew')}</h3>
              <p className="text-13 text-zinc-400">{t('owner.accounts.setNewBody')}</p>
              <label className={label}>
                {t('owner.accounts.newPassword')}
                <span className="flex gap-2">
                  <input
                    type="text"
                    value={password}
                    onChange={(event) => {
                      setPassword(event.target.value)
                      setTooShort(false)
                    }}
                    aria-invalid={tooShort || undefined}
                    className={cn(input, 'flex-1 font-normal', tooShort && 'border-brand-light')}
                  />
                  <Button variant="outline" size="sm" className="shrink-0" onClick={() => setPassword(makePassword())}>
                    {t('owner.accounts.generate')}
                  </Button>
                </span>
              </label>
              {tooShort && <p className="-mt-2 text-sm font-semibold text-brand-light">{t('backOffice.passwordShort')}</p>}
              <Checkbox compact label={t('owner.accounts.sendSms')} checked={texting} onChange={(event) => setSendSms(event.target.checked)} />
              <Checkbox compact label={t('owner.accounts.askOwn')} checked={askOwn} onChange={(event) => setAskOwn(event.target.checked)} />
              {failed && <Alert tone="danger" title={failed} />}
              {done && (
                <Alert tone="success" title={done.kind === 'reset' ? t('owner.accounts.done', { name: selected.name }) : t('owner.accounts.signedOut')}>
                  {done.kind === 'reset' && t('backOffice.send.recorded', { ref: done.ref })}
                </Alert>
              )}
              <Button type="submit" size="lg" disabled={reset.isPending}>
                {t('owner.accounts.submit')}
              </Button>
              <span className="text-xs text-zinc-400">{t('owner.accounts.recorded')}</span>
            </form>
          </Card>
          )}
        </div>
      </PageBody>
    </>
  )
}
