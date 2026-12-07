import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSession } from '@/features/auth/session'
import { ledgerCsvUrl, useLedger, type LedgerRow as ApiRow } from '@/features/office/queries'
import { ReportControls } from '@/features/reports/ReportControls'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { useReportPeriod } from '@/features/reports/usePeriod'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { ChipGroup } from '@/shared/ui/Choice'
import { SearchField } from '@/shared/ui/Fields'
import { LedgerNote, LedgerTable, type LedgerEvent, type LedgerRow } from './LedgerTable'

/** A filter chip: its label and the API's reference chips (null: everything). */
export type LedgerChip = { label: string; events: string[] | null }

/** Turns the API's rows into the table's, seen from the signed-in account (what left it is negative). */
function useRows(rows: ApiRow[]): LedgerRow[] {
  const { t } = useTranslation()
  const me = useSession().data?.accountId
  const arrow = t('backOffice.arrow')
  const name = (p: { id: string; name: string }) => (p.id === 'OWNER' ? t('backOffice.roles.owner') : `${p.id} · ${p.name}`)
  const party = (p?: { id: string; name: string }) => {
    if (!p) return t('backOffice.ledger.details.newFunds')
    return p.id === me ? t('backOffice.you', { name: name(p) }) : name(p)
  }
  return rows.map((r) => {
    const moved = fromMillimes(r.amountMillimes ?? 0)
    const sign = r.from?.id === me ? -1 : 1
    const base = { when: r.at, ref: r.ref, by: r.type === 'SI' ? t('backOffice.system') : party(r.by) }
    const route = `${party(r.from)} ${arrow} ${party(r.to)}`
    // A player's cash going on hold (a withdrawal, a cash-out code) or back: the money stays theirs.
    if (r.from && r.from.id === r.to?.id) {
      const event: LedgerEvent = r.kind === 'code_release' || r.kind === 'withdrawal_release' ? 'holdReleased' : 'fundsHeld'
      return { ...base, event, details: party(r.from), amount: moved, unsigned: true }
    }
    switch (r.kind) {
      case 'reserve_addition':
        return { ...base, event: 'fundsAdded', details: `${t('backOffice.ledger.details.newFunds')} ${arrow} ${t('backOffice.ownerReserve')}`, amount: moved }
      case 'take_back':
        return { ...base, event: 'fundsReturned', details: route, amount: sign * moved }
      case 'funds_request': {
        const event: LedgerEvent = r.from?.id === me ? 'requestSent' : r.to?.id === me ? 'requestReceived' : 'fundsRequested'
        return { ...base, event, details: r.note ? `${route} · "${r.note}"` : route, amount: moved, pending: r.status === 'open' }
      }
      case 'password_reset':
        return { ...base, event: 'passwordReset', details: party(r.to) }
      case 'sign_in':
        return { ...base, event: 'signInBlocked', details: <>{party(r.to)} · {ltr(r.note ?? '')}</>, text: `${party(r.to)} · ${r.note ?? ''}` }
      default: // transfers, request fills, opening funds, top-ups
        return { ...base, event: r.to?.id === me ? 'fundsReceived' : 'fundsSent', details: route, amount: r.to?.id === me ? moved : sign * moved }
    }
  }) as LedgerRow[]
}

/** The ledger screen for the owner and super admins: filters, period and search go to GET /office/ledger; Export downloads ledger.csv. */
export function OfficeLedger({ chips, note, search }: { chips: Record<string, LedgerChip>; note: ReactNode; search?: boolean }) {
  const { t } = useTranslation()
  const [chip, setChip] = useState(Object.keys(chips)[0]!)
  const { range } = useReportPeriod()
  const [query, setQuery] = useState('')
  const [cursors, setCursors] = useState<string[]>([]) // pages read so far; the last is the one shown
  const filter = { events: chips[chip]!.events ?? undefined, q: query.trim() || undefined, ...range }
  const ledger = useLedger({ ...filter, cursor: cursors.at(-1) })
  const rows = useRows(ledger.data?.rows ?? [])
  const restart = () => setCursors([])
  const next = ledger.data?.nextCursor

  return (
    <>
      <PageHeader title={t('backOffice.ledger.title')}>
        <ReportControls
          periods={['last14', 'thisMonth', 'allTime']}
          onChange={restart}
          csv={{ url: ledgerCsvUrl(filter) }}
        />
      </PageHeader>
      <PageBody>
        <div className="flex flex-wrap items-center gap-2.5">
          <ChipGroup
            label={t('backOffice.cols.event')}
            value={chip}
            onChange={(key) => {
              setChip(key)
              restart()
            }}
            options={Object.entries(chips).map(([value, c]) => ({ value, label: c.label }))}
          />
          {search && (
            <SearchField
              className="ms-auto w-[260px] max-w-full"
              label={t('backOffice.ledger.searchLabel')}
              placeholder={t('backOffice.ledger.searchPlaceholder')}
              value={query}
              onChange={(event) => {
                setQuery(event.target.value)
                restart()
              }}
            />
          )}
        </div>
        {ledger.error ? <Alert tone="danger" title={t(errorKey(ledger.error))} /> : <LedgerTable rows={rows} />}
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
        <LedgerNote>{note}</LedgerNote>
      </PageBody>
    </>
  )
}
