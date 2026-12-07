import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useNetwork, useOverview } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { buttonClass } from '@/shared/ui/buttonClass'
import { SearchField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile } from '@/shared/ui/Stat'
import { StatusDot, Tag } from '@/shared/ui/Tag'

const connector = 'block self-center w-0.5 bg-zinc-600'

/** The whole tree: owner → super admins → admins, with balances and who is paused. */
export default function NetworkPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [query, setQuery] = useState('')
  const overview = useOverview()
  // The API filters: a super admin that matches keeps all its admins; otherwise only the matching admins show.
  const network = useNetwork(query.trim())
  const reserve = fromMillimes(overview.data?.balanceMillimes ?? 0)
  const shown = (network.data?.superAdmins ?? []).map((sa) => ({
    name: `${sa.id} · ${sa.name}`,
    balance: fromMillimes(sa.balanceMillimes),
    players: sa.players,
    admins: (sa.admins ?? []).map((a) => ({ name: `${a.id} · ${a.name}`, paused: a.status !== 'active', players: a.players, balance: fromMillimes(a.balanceMillimes) })),
  }))

  return (
    <>
      <PageHeader title={t('backOffice.nav.network')}>
        <SearchField
          className="w-[260px] max-w-full"
          label={t('owner.network.searchLabel')}
          placeholder={t('owner.network.searchPlaceholder')}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
        <Link to="/owner/network/new" className={buttonClass({ variant: 'outline' })}>
          <Icon name="plus" size={16} />
          {t('owner.createSuperAdmin.title')}
        </Link>
        <BalanceTile label={t('backOffice.ownerReserve')} value={f.money(reserve)} />
      </PageHeader>
      <PageBody>
        <div className="flex flex-col">
        <div className="flex w-80 max-w-full flex-col gap-1 self-center rounded-2xl bg-brand px-[18px] py-4 text-center">
          <span className="text-xs font-extrabold uppercase tracking-[1.6px]">{t('backOffice.roles.owner')}</span>
          <span className="font-display text-32 font-black leading-none">{f.money(reserve)}</span>
          <span className="text-13">{t('owner.network.summary', { superAdmins: overview.data?.superAdmins ?? 0, admins: overview.data?.admins ?? 0, players: f.count(overview.data?.players ?? 0) })}</span>
        </div>
        <span aria-hidden="true" className={`${connector} h-[22px]`} />
        <span aria-hidden="true" className="mx-[16.66%] hidden h-0.5 bg-zinc-600 md:block" />

        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(300px,100%),1fr))] gap-5">
          {shown.map((sa) => (
            <section key={sa.name} aria-label={sa.name} className="flex flex-col">
              <span aria-hidden="true" className={`${connector} h-[22px]`} />
              <div className="flex flex-col gap-1 rounded-2xl bg-zinc-100 px-4 py-3.5 text-ground">
                <span className="flex items-center justify-between gap-2">
                  <span className="text-17 font-extrabold">{sa.name}</span>
                  <Tag small tone="black">
                    {t('backOffice.roles.super_admin')}
                  </Tag>
                </span>
                <span className="font-display text-28 font-black leading-none">{f.money(sa.balance)}</span>
                <span className="text-13 text-zinc-700">{t('backOffice.saSummary', { admins: sa.admins.length, players: f.count(sa.players) })}</span>
              </div>
              <span aria-hidden="true" className={`${connector} h-4`} />
              <ul className="overflow-hidden rounded-2xl border border-zinc-800 bg-surface tabular-nums">
                {sa.admins.map((admin) => (
                  <li key={admin.name} className="flex items-center gap-2.5 border-b border-line px-3.5 py-[11px] last:border-b-0">
                    <StatusDot tone={admin.paused ? 'off' : 'on'} />
                    <span className="flex flex-1 flex-col">
                      <span className="text-15 font-bold">{admin.name}</span>
                      {admin.paused ? (
                        <span className="text-xs text-brand-light">
                          {t('backOffice.paused')} · {t('backOffice.players', { count: admin.players })}
                        </span>
                      ) : (
                        <span className="text-xs text-zinc-400">{t('backOffice.players', { count: admin.players })}</span>
                      )}
                    </span>
                    <span className="text-sm font-extrabold">{f.amount(admin.balance)}</span>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
        {shown.length === 0 && <p className="mt-4 text-center text-15 text-zinc-400">{t('backOffice.noMatch')}</p>}
        <p className="mt-4 text-13 text-zinc-400">{t('owner.network.legend')}</p>
        </div>
      </PageBody>
    </>
  )
}
