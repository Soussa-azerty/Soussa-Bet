import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { movementTone, useParty, type Movement } from '@/features/ledger/display'
import { useLedger, useOverview, useResetRequests } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { Alert } from '@/shared/ui/Alert'
import { Card, CardHeader } from '@/shared/ui/Card'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { BalanceTile, StatTile } from '@/shared/ui/Stat'
import { Tag } from '@/shared/ui/Tag'

const actions: Array<{ to: string; key: 'addFunds' | 'send' | 'accounts' | 'network' | 'rtp'; icon: IconName; look: string; iconLook?: string }> = [
  { to: '/owner/add-funds', key: 'addFunds', icon: 'plusCircle', look: 'bg-brand text-white' },
  { to: '/owner/send', key: 'send', icon: 'arrowRight', look: 'bg-zinc-100 text-ground' },
  { to: '/owner/accounts', key: 'accounts', icon: 'lock', look: 'border border-zinc-800 bg-surface', iconLook: 'text-brand-light' },
  { to: '/owner/network', key: 'network', icon: 'network', look: 'border border-zinc-800 bg-surface', iconLook: 'text-brand-light' },
  { to: '/owner/rtp', key: 'rtp', icon: 'chart', look: 'border border-zinc-800 bg-surface', iconLook: 'text-brand-light' },
]

const bucketColors = { reserve: 'bg-zinc-100', superAdmins: 'bg-brand', admins: 'bg-brand-dark', players: 'bg-zinc-700' } as const

export default function OverviewPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const party = useParty()
  const overview = useOverview()
  const latest = useLedger({ events: ['TX'], limit: 5 })
  const waiting = useResetRequests().data?.length ?? 0
  if (!overview.data) return overview.error ? <Alert tone="danger" title={t(errorKey(overview.error))} /> : null
  const { balanceMillimes, holdings, superAdmins, admins, players } = overview.data
  const amounts = {
    reserve: fromMillimes(balanceMillimes),
    superAdmins: fromMillimes(holdings.superAdminsMillimes),
    admins: fromMillimes(holdings.adminsMillimes),
    players: fromMillimes(holdings.playersMillimes),
  }
  // Every TND issued is somewhere: the reserve, or a balance below it.
  const issued = amounts.reserve + amounts.superAdmins + amounts.admins + amounts.players
  const buckets = (Object.keys(bucketColors) as Array<keyof typeof bucketColors>).map((key) => ({
    key,
    amount: amounts[key],
    share: issued > 0 ? (amounts[key] / issued) * 100 : 0,
    color: bucketColors[key],
  }))
  // Movements seen from the reserve: what left it, what came in, what came back.
  const movements = (latest.data?.rows ?? []).map((r) => ({
    when: r.at,
    ref: r.ref,
    type: (r.kind === 'reserve_addition' ? 'added' : r.kind === 'take_back' ? 'returned' : r.from?.id === 'OWNER' ? 'sent' : 'received') as Movement,
    from: r.from ? (r.from.id === 'OWNER' ? 'reserve' : `${r.from.id} · ${r.from.name}`) : 'newFunds',
    to: r.to ? (r.to.id === 'OWNER' ? 'reserve' : `${r.to.id} · ${r.to.name}`) : '',
    amount: fromMillimes(r.amountMillimes ?? 0) * (r.from?.id === 'OWNER' ? -1 : 1),
  }))

  return (
    <>
      <PageHeader title={t('backOffice.nav.overview')}>
        <BalanceTile label={t('backOffice.ownerReserve')} value={f.money(amounts.reserve)} />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(210px,1fr))] gap-3.5">
          <StatTile tone="red" label={t('owner.overview.totalIssued')} value={f.amount(issued)} caption={t('owner.overview.totalIssuedCaption')} />
          <StatTile label={t('owner.overview.inNetwork')} value={f.amount(issued - amounts.reserve)} caption={t('owner.overview.inNetworkCaption')} />
          <StatTile label={t('owner.overview.heldByPlayers')} value={f.amount(amounts.players)} caption={t('owner.overview.heldByPlayersCaption')} />
          <StatTile tone="light" label={t('owner.overview.network')} value={`${superAdmins} · ${admins}`} caption={t('owner.overview.networkCaption')} />
        </div>

        <div className="flex flex-wrap items-start gap-5">
          <Card aria-labelledby="where-h" className="min-w-0 flex-[999_1_520px] p-5">
            <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
              <h2 id="where-h" className="text-lg font-extrabold">
                {t('owner.overview.whereMoney')}
              </h2>
              <span className="text-sm text-zinc-400">{t('owner.overview.issued', { amount: f.money(issued) })}</span>
            </div>
            <div aria-hidden="true" className="mb-3.5 flex h-[22px] gap-[3px] overflow-hidden rounded-md">
              {buckets.map((b) => (
                <span key={b.key} className={b.color} style={{ flex: `${b.share} 1 0` }} />
              ))}
            </div>
            <ul className="tabular-nums">
              {buckets.map((b) => (
                <li key={b.key} className="flex items-center gap-3 border-b border-line py-[11px] last:border-b-0">
                  <span className={cn('size-3 rounded-[3px]', b.color)} />
                  <span className="flex-1 text-15">{t(`owner.overview.buckets.${b.key}`)}</span>
                  <span className="text-15 font-extrabold">{f.money(b.amount)}</span>
                  <span className="w-[52px] text-end text-sm text-zinc-400">{f.percent(b.share)}</span>
                </li>
              ))}
            </ul>
          </Card>

          <div className="flex min-w-0 flex-[1_1_300px] flex-col gap-3">
            {actions.map((a) => (
              <Link key={a.key} to={a.to} className={cn('flex items-center gap-3.5 rounded-2xl p-[18px]', a.look)}>
                <Icon name={a.icon} size={28} className={cn('shrink-0', a.iconLook)} />
                <span className="flex flex-col">
                  <span className="text-lg font-extrabold">{t(`owner.overview.actions.${a.key}.title`)}</span>
                  <span className={cn('text-sm', a.iconLook && 'text-zinc-400')}>
                    {a.key === 'accounts' && waiting > 0
                      ? `${t('owner.accounts.waiting')}: ${f.count(waiting)}`
                      : t(`owner.overview.actions.${a.key}.body`, { superAdmins, admins, players: f.count(players) })}
                  </span>
                </span>
              </Link>
            ))}
          </div>
        </div>

        <Card aria-labelledby="mv-h" className="overflow-hidden">
          <CardHeader id="mv-h" title={t('owner.overview.latestMovements')}>
            <Link to="/owner/ledger" className="text-15 font-bold text-brand-light">
              {t('backOffice.openLedger')}
            </Link>
          </CardHeader>
          <div className="overflow-x-auto">
            <table className="data-table min-w-[680px]">
              <thead>
                <tr>
                  <th scope="col">{t('backOffice.cols.when')}</th>
                  <th scope="col">{t('backOffice.cols.type')}</th>
                  <th scope="col">{t('backOffice.cols.fromTo')}</th>
                  <th scope="col">{t('backOffice.cols.ref')}</th>
                  <th scope="col" className="text-end">
                    {t('backOffice.cols.amountTnd')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {movements.map((m) => (
                  <tr key={m.ref}>
                    <td className="text-zinc-300">{f.dateTime(m.when)}</td>
                    <td>
                      <Tag tone={movementTone[m.type]}>{t(`backOffice.movement.${m.type}`)}</Tag>
                    </td>
                    <td>
                      {party(m.from)} {t('backOffice.arrow')} <strong>{party(m.to)}</strong>
                    </td>
                    <td className="text-zinc-400">{m.ref}</td>
                    <td className="text-end font-extrabold">{f.amount(m.amount, { signed: true })}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </PageBody>
    </>
  )
}
