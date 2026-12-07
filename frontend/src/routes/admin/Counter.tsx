import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink, useLocation } from 'react-router'
import { useCounter, useCounterPlayers } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { ltr } from '@/shared/lib/bidi'
import { cn } from '@/shared/lib/cn'
import { Card, ListCard } from '@/shared/ui/Card'
import { SearchField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile } from '@/shared/ui/Stat'
import { eyebrow } from '@/shared/ui/styles'
import { Tag } from '@/shared/ui/Tag'

const tabs = [
  { to: '/admin/counter', key: 'topUp' },
  { to: '/admin/counter/cash-out', key: 'cashOut' },
  { to: '/admin/counter/code', key: 'code' },
] as const

/**
 * The admin's shop counter: find a player on the start side, one action in the middle, today's drawer on the end side.
 * Without `selected` there's no player list (a cash-out code names its own player); `aside` replaces "Latest at the counter".
 */
export function Counter({ selected, aside, children }: { selected?: { id: string; choose: (id: string) => void }; aside?: ReactNode; children: ReactNode }) {
  const { t } = useTranslation()
  const f = useFormat()
  const { search } = useLocation()
  const [query, setQuery] = useState('')
  const dashboard = useCounter().data
  // The server matches the name, the ID or the mobile (spaces don't matter).
  const found = useCounterPlayers(query.trim()).data?.players ?? []
  const drawer = dashboard?.drawer ?? { takenMillimes: 0, paidMillimes: 0, inDrawerMillimes: 0 }
  const latest = dashboard?.latest ?? []
  const money = (m: number) => f.money(fromMillimes(m), { cents: true })

  return (
    <>
      <PageHeader title={t('backOffice.nav.counter')}>
        <BalanceTile label={t('backOffice.myBalance')} value={money(dashboard?.floatMillimes ?? 0)} />
        <BalanceTile light label={t('backOffice.cashInDrawer')} value={money(drawer.inDrawerMillimes)} />
      </PageHeader>
      <PageBody>
        <div className="flex flex-wrap items-start gap-[18px]">
          {selected && (
            <Card aria-labelledby="find-h" className="flex min-w-0 flex-[1_1_280px] flex-col gap-2.5 p-4">
              <h2 id="find-h" className={eyebrow}>
                {t('admin.counter.findPlayer')}
              </h2>
              <SearchField label={t('admin.counter.findPlayer')} placeholder={t('admin.counter.findPlaceholder')} value={query} onChange={(event) => setQuery(event.target.value)} />
              <div role="radiogroup" aria-labelledby="find-h" className="flex flex-col gap-2.5">
                {found.length === 0 && <p className="py-2 text-center text-sm text-zinc-400">{t('backOffice.noMatch')}</p>}
                {found.map((p) => (
                  <label
                    key={p.id}
                    className="flex cursor-pointer items-center justify-between gap-2.5 rounded-xl border-2 border-zinc-800 px-3.5 py-2.5 has-checked:border-brand has-checked:bg-brand-wash has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-brand-light"
                  >
                    <input type="radio" name="player" checked={p.id === selected.id} onChange={() => selected.choose(p.id)} className="sr-only" />
                    <span className="flex min-w-0 flex-col">
                      <span className="font-bold">{p.name}</span>
                      <span className="text-xs text-zinc-400">
                        {p.id} · {ltr(p.maskedMobile)}
                      </span>
                    </span>
                    <span className="font-extrabold tabular-nums">{f.amount(fromMillimes(p.cashMillimes), { cents: true })}</span>
                  </label>
                ))}
              </div>
              <span className="text-xs text-zinc-400">{t('admin.counter.balancesNote')}</span>
            </Card>
          )}

          <section aria-label={t('admin.counter.action')} className="flex min-w-0 flex-[2_1_400px] flex-col gap-3.5">
            <nav aria-label={t('admin.counter.action')} className="grid grid-cols-3 gap-1 rounded-[14px] border border-zinc-800 bg-ink p-[5px]">
              {tabs.map((tab) => (
                <NavLink
                  key={tab.key}
                  // Keeps ?player= so the chosen player follows the tabs.
                  to={{ pathname: tab.to, search }}
                  end
                  className={({ isActive }) =>
                    cn(
                      'flex min-h-[46px] items-center justify-center rounded-[10px] px-2 text-center text-base',
                      isActive ? 'bg-brand font-extrabold text-white' : 'font-bold text-zinc-200 hover:bg-surface',
                    )
                  }
                >
                  {t(`admin.counter.tabs.${tab.key}`)}
                </NavLink>
              ))}
            </nav>
            {children}
          </section>

          <div className="flex min-w-0 flex-[1_1_300px] flex-col gap-[18px]">
            <Card aria-labelledby="drawer-h" className="flex flex-col gap-2.5 px-[18px] py-4 tabular-nums">
              <h2 id="drawer-h" className={eyebrow}>
                {t('admin.counter.drawer')}
              </h2>
              <div className="flex justify-between text-15">
                <span className="text-zinc-300">{t('admin.counter.cashTaken')}</span>
                <span className="font-extrabold">{money(drawer.takenMillimes)}</span>
              </div>
              <div className="flex justify-between text-15">
                <span className="text-zinc-300">{t('admin.counter.cashPaid')}</span>
                <span className="font-extrabold">{money(drawer.paidMillimes)}</span>
              </div>
              <div className="flex flex-wrap items-baseline justify-between gap-1.5 border-t border-dashed border-zinc-700 pt-2.5">
                <span className="text-15 font-extrabold">{t('admin.counter.shouldBe')}</span>
                <span className="font-display text-32 font-black leading-none">{money(drawer.inDrawerMillimes)}</span>
              </div>
            </Card>
            {aside ?? (
              <ListCard
                title={t('admin.counter.latest')}
                footer={
                  <Link to="/admin/transfers" className="text-brand-light">
                    {t('admin.counter.openTransfers')}
                  </Link>
                }
              >
                {latest.slice(0, 5).map((row) => (
                  <li key={row.ref} className="flex items-center gap-2.5 border-t border-line px-[18px] py-[11px]">
                    <Tag tone={row.kind === 'topUp' ? 'light' : 'sent'} className="w-[74px] text-center text-xs">
                      {t(`admin.counter.kinds.${row.kind}`)}
                    </Tag>
                    <span className="flex flex-1 flex-col">
                      <span className="text-sm font-bold">{row.playerName}</span>
                      <span className="text-xs text-zinc-400">{f.time(row.at)}</span>
                    </span>
                    <span className="text-sm font-extrabold">{f.amount(fromMillimes(row.amountMillimes), { cents: true, signed: true })}</span>
                  </li>
                ))}
              </ListCard>
            )}
          </div>
        </div>
      </PageBody>
    </>
  )
}

/** The chosen player: avatar, name and a big figure on the end side. `light` is the white variant for codes; `children` sit underneath. */
export function PlayerSummary({
  name,
  meta,
  value,
  caption,
  light = false,
  children,
}: {
  name: string
  meta: string
  value: string
  caption: string
  light?: boolean
  children?: ReactNode
}) {
  return (
    <div className={cn('flex flex-col gap-3.5 rounded-[18px]', light ? 'bg-zinc-100 p-5 text-ground' : 'border border-zinc-800 bg-surface p-4')}>
      <div className="flex flex-wrap items-center gap-3.5">
        <span className="flex size-[52px] shrink-0 items-center justify-center rounded-full bg-brand text-white">
          <Icon name="user" size={24} />
        </span>
        <span className="flex flex-[1_1_200px] flex-col gap-0.5">
          <span className="text-19 font-extrabold">{name}</span>
          <span className={cn('text-13', light ? 'text-zinc-700' : 'text-zinc-400')}>{meta}</span>
        </span>
        <span className="flex flex-col items-end">
          {light && <span className="text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-700">{caption}</span>}
          <span className={cn('font-display font-black leading-none', light ? 'text-44' : 'text-34')}>{value}</span>
          {!light && <span className="text-13 text-zinc-400">{caption}</span>}
        </span>
      </div>
      {children}
    </div>
  )
}

/** "New balance" / "Drawer after" line under a counter action. */
export function ResultRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 rounded-[14px] border border-zinc-800 bg-ground px-4 py-3.5">
      <span className="text-15 font-bold">{label}</span>
      <span className="font-display text-32 font-black leading-none">{value}</span>
    </div>
  )
}
