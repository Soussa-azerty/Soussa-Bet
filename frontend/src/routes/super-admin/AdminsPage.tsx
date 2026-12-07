import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSession } from '@/features/auth/session'
import { useAccounts, useGamingReport, useNetwork, usePause, useSendContext } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { SearchField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { Tag } from '@/shared/ui/Tag'

/** Every counter under this super admin, with today's cash in and out. */
export default function AdminsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useSession().data?.accountId
  const network = useNetwork()
  const today = useGamingReport({})
  const devices = useAccounts({ role: 'admin' })
  const context = useSendContext()
  const pause = usePause()
  const [status, setStatus] = useState<'all' | 'active' | 'paused'>('all')
  const [query, setQuery] = useState('')
  // One row per counter: status and balance from the network, today's cash from the gaming report, the device from the accounts list.
  const todayOf = new Map((today.data?.rows ?? []).map((r) => [r.id, r]))
  const deviceOf = new Map((devices.data?.accounts ?? []).map((a) => [a.id, a.device]))
  const asked = new Set((context.data?.requests ?? []).map((r) => r.fromId))
  const admins = (network.data?.superAdmins.find((sa) => sa.id === me)?.admins ?? []).map((a) => ({
    id: a.id,
    name: `${a.id} · ${a.name}`,
    paused: a.status !== 'active',
    players: a.players,
    balance: fromMillimes(a.balanceMillimes),
    topUpsToday: fromMillimes(todayOf.get(a.id)?.topUpsMillimes ?? 0),
    cashOutsToday: fromMillimes(todayOf.get(a.id)?.cashOutsMillimes ?? 0),
    device: deviceOf.get(a.id),
    askedForFunds: asked.has(a.id),
  }))
  const isPaused = (id: string) => admins.find((a) => a.id === id)?.paused ?? false
  const ofStatus = (s: typeof status) => admins.filter((a) => s === 'all' || (s === 'paused') === a.paused)
  const shown = ofStatus(status).filter((a) => a.name.toLowerCase().includes(query.trim().toLowerCase()))
  const togglePause = (id: string) => pause.mutate({ id, pause: !isPaused(id) })

  return (
    <>
      <PageHeader title={t('backOffice.nav.admins')}>
        <Link to="/super-admin/admins/new" className={buttonClass({ size: 'lg' })}>
          <Icon name="plus" size={18} />
          {t('superAdmin.admins.create')}
        </Link>
      </PageHeader>
      <PageBody>
        <p className="text-15 text-zinc-400">{t('superAdmin.admins.intro')}</p>
        <div className="flex flex-wrap items-center gap-2.5">
          <ChipGroup
            label={t('superAdmin.admins.statusFilter')}
            value={status}
            onChange={(value) => setStatus(value as typeof status)}
            options={(['all', 'active', 'paused'] as const).map((key) => ({ value: key, label: `${t(`superAdmin.admins.filters.${key}`)} ${ofStatus(key).length}` }))}
          />
          <SearchField
            className="ms-auto w-[260px] max-w-full"
            label={t('superAdmin.admins.searchLabel')}
            placeholder={t('superAdmin.admins.searchPlaceholder')}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
        </div>
        <Card className="overflow-x-auto">
          <table className="data-table min-w-[900px]">
            <thead>
              <tr>
                <th scope="col">{t('backOffice.cols.admin')}</th>
                <th scope="col" className="text-end">
                  {t('superAdmin.admins.cols.players')}
                </th>
                <th scope="col" className="text-end">
                  {t('superAdmin.admins.cols.todayInOut')}
                </th>
                <th scope="col" className="text-end">
                  {t('superAdmin.admins.cols.balance')}
                </th>
                <th scope="col">{t('backOffice.cols.signedInOn')}</th>
                <th scope="col">
                  <span className="sr-only">{t('backOffice.cols.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.map((a) => (
                <tr key={a.id} className={isPaused(a.id) ? 'opacity-60' : undefined}>
                  <td>
                    <span className="flex flex-col">
                      <span className="flex flex-wrap items-center gap-2">
                        <span className="font-bold">{a.name}</span>
                        <Tag small tone={isPaused(a.id) ? 'muted' : 'light'}>
                          {isPaused(a.id) ? t('backOffice.paused') : t('backOffice.active')}
                        </Tag>
                        {a.askedForFunds && (
                          <Tag small tone="brand">
                            {t('superAdmin.admins.askedForFunds')}
                          </Tag>
                        )}
                      </span>
                      <span className="text-13 text-zinc-400">[Manager name] · {ltr('+216 [PHONE]')}</span>
                    </span>
                  </td>
                  <td className="text-end">{f.count(a.players)}</td>
                  <td className="text-end text-zinc-300">
                    {f.amount(a.topUpsToday, { signed: true })} / {f.amount(-a.cashOutsToday, { signed: true })}
                  </td>
                  <td className="text-end font-extrabold">{f.amount(a.balance)}</td>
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
                  <td className="whitespace-nowrap text-end">
                    <span className="inline-flex gap-1.5">
                      <Link to={`/super-admin/send?to=${a.id}`} className={buttonClass({ variant: a.askedForFunds ? 'primary' : 'outline', size: 'sm' })}>
                        {t('backOffice.nav.send')}
                      </Link>
                      <Button variant="outline" size="sm" aria-pressed={isPaused(a.id)} disabled={pause.isPending} onClick={() => togglePause(a.id)}>
                        {isPaused(a.id) ? t('superAdmin.admins.resume') : t('superAdmin.admins.pause')}
                      </Button>
                    </span>
                  </td>
                </tr>
              ))}
              {shown.length === 0 && (
                <tr>
                  <td colSpan={6} className="text-center text-zinc-400">
                    {t('backOffice.noMatch')}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </Card>
        <p className="text-sm text-zinc-400">{t('superAdmin.admins.footnote')}</p>
      </PageBody>
    </>
  )
}
