import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { usePlayerList } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { inPeriod, nowIso } from '@/shared/lib/period'
import { Alert } from '@/shared/ui/Alert'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { SearchField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { Tag, type TagTone } from '@/shared/ui/Tag'
type Status = 'new' | 'active' | 'onBreak'

const statusTone: Record<Status, TagTone> = { new: 'light', active: 'success', onBreak: 'muted' }

type Filter = 'all' | 'today' | 'onBreak'

/** Everyone registered at this counter, with quick top-up and cash-out. */
export default function PlayersPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const [cursors, setCursors] = useState<string[]>([]) // pages read so far; the last is the one shown
  // The server matches the name, the ID or the mobile.
  const list = usePlayerList({ filter, q: query.trim(), cursor: cursors.at(-1) })
  const shown = list.data?.players ?? []
  const next = list.data?.nextCursor

  return (
    <>
      <PageHeader title={t('backOffice.nav.players')}>
        <Link to="/admin/create-player" className={buttonClass({ size: 'lg' })}>
          <Icon name="plus" size={18} />
          {t('backOffice.nav.createPlayer')}
        </Link>
      </PageHeader>
      <PageBody>
        <div className="flex flex-wrap items-center gap-2.5">
          <ChipGroup
            label={t('admin.players.filter')}
            value={filter}
            onChange={(value) => {
              setFilter(value as Filter)
              setCursors([])
            }}
            options={(['all', 'today', 'onBreak'] as const).map((key) => ({ value: key, label: `${t(`admin.players.filters.${key}`)} ${list.data?.counts[key] ?? ''}`.trim() }))}
          />
          <SearchField
            className="ms-auto w-[280px] max-w-full"
            label={t('admin.counter.findPlayer')}
            placeholder={t('admin.counter.findPlaceholder')}
            value={query}
            onChange={(event) => {
              setQuery(event.target.value)
              setCursors([])
            }}
          />
        </div>
        {list.error && <Alert tone="danger" title={t(errorKey(list.error))} />}
        <Card className="overflow-x-auto">
          <table className="data-table min-w-[900px]">
            <thead>
              <tr>
                <th scope="col">{t('admin.players.cols.player')}</th>
                <th scope="col" className="text-end">
                  {t('admin.players.cols.balance')}
                </th>
                <th scope="col">{t('admin.players.cols.lastTopUp')}</th>
                <th scope="col">{t('backOffice.cols.signedInOn')}</th>
                <th scope="col">{t('admin.players.cols.status')}</th>
                <th scope="col">
                  <span className="sr-only">{t('backOffice.cols.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.length === 0 && (
                <tr>
                  <td colSpan={6} className="text-center text-zinc-400">
                    {t('backOffice.noMatch')}
                  </td>
                </tr>
              )}
              {shown.map((p) => (
                <tr key={p.id}>
                  <td>
                    <span className="flex flex-col">
                      <span className="font-bold">{p.name}</span>
                      <span className="text-13 text-zinc-400">
                        {p.id} · {ltr(p.maskedMobile)}
                      </span>
                    </span>
                  </td>
                  <td className="text-end font-extrabold">{f.amount(fromMillimes(p.cashMillimes), { cents: true })}</td>
                  <td className="text-zinc-300">
                    {!p.lastTopUpAt ? '—' : inPeriod(p.lastTopUpAt, 'today', nowIso()) ? t('backOffice.today', { time: f.time(p.lastTopUpAt) }) : f.dateTime(p.lastTopUpAt)}
                  </td>
                  <td>
                    {p.device ? (
                      <>
                        <span className="block">{p.device.label}</span>
                        <span className="text-13 text-zinc-400">{t('auth.login.ip', { ip: ltr(p.device.ip) })}</span>
                      </>
                    ) : (
                      <span className="text-zinc-400">{p.status === 'new' ? t('admin.players.notSignedIn') : t('owner.accounts.noDevice')}</span>
                    )}
                  </td>
                  <td>
                    <Tag tone={statusTone[p.status]} className="text-xs">
                      {t(`admin.players.status.${p.status}`)}
                    </Tag>
                  </td>
                  <td className="whitespace-nowrap text-end">
                    {p.status === 'onBreak' ? (
                      <Button variant="outline" size="sm" disabled>
                        {t('admin.players.topUpPaused')}
                      </Button>
                    ) : (
                      <span className="inline-flex gap-1.5">
                        <Link to={`/admin/counter?player=${p.id}`} className={buttonClass({ variant: 'outline', size: 'sm' })}>
                          {t('admin.counter.tabs.topUp')}
                        </Link>
                        <Link to={`/admin/counter/cash-out?player=${p.id}`} className={buttonClass({ variant: 'outline', size: 'sm' })}>
                          {t('admin.counter.tabs.cashOut')}
                        </Link>
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
        <div className="flex gap-2.5">
          {cursors.length > 0 && (
            <Button variant="outline" onClick={() => setCursors(cursors.slice(0, -1))}>
              {t('backOffice.ledger.newer')}
            </Button>
          )}
          {next && (
            <Button variant="outline" onClick={() => setCursors([...cursors, next])}>
              {t('backOffice.ledger.older')}
            </Button>
          )}
        </div>
        <p className="text-sm text-zinc-400">
          {t('admin.players.footnote')}{' '}
          <Link to="/forgot-password" className="font-bold text-brand-light">
            {t('admin.players.sendReset')}
          </Link>
          .
        </p>
      </PageBody>
    </>
  )
}
