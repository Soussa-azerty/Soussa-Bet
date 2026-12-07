import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { en } from '@/i18n/en'
import { useFormat } from '@/i18n/useFormat'
import { cn } from '@/shared/lib/cn'
import { Card } from '@/shared/ui/Card'
import { Icon } from '@/shared/ui/Icon'
import { Tag, type TagTone } from '@/shared/ui/Tag'

export type LedgerEvent = keyof typeof en.backOffice.ledger.events

export type LedgerRow = {
  when: string
  event: LedgerEvent
  details: ReactNode
  by: string
  ref: string
  /** Signed TND; leave out for events that move no money. */
  amount?: number
  /** A request not yet answered: amount shown, but greyed and unsigned. */
  pending?: boolean
  /** Money that stayed with its account (a player's own hold): amount shown without a sign. */
  unsigned?: boolean
  /** Plain words for search and CSV when `details` is markup. */
  text?: string
}

const eventTone: Record<LedgerEvent, TagTone> = {
  passwordReset: 'muted',
  signInBlocked: 'sent',
  fundsRequested: 'dashed',
  requestSent: 'dashed',
  requestReceived: 'brand',
  adminPaused: 'light',
  settingChanged: 'outline',
  fundsSent: 'brand',
  fundsAdded: 'success',
  fundsReceived: 'success',
  fundsReturned: 'outline',
  fundsHeld: 'dashed',
  holdReleased: 'muted',
}

/** Append-only record shown to the owner and super admins; each level sees what happened below it. */
export function LedgerTable({ rows }: { rows: LedgerRow[] }) {
  const { t } = useTranslation()
  const f = useFormat()

  return (
    <Card className="overflow-x-auto">
      <table className="data-table min-w-[860px]">
        <thead>
          <tr>
            <th scope="col">{t('backOffice.cols.when')}</th>
            <th scope="col">{t('backOffice.cols.event')}</th>
            <th scope="col">{t('backOffice.cols.details')}</th>
            <th scope="col">{t('backOffice.cols.by')}</th>
            <th scope="col">{t('backOffice.cols.ref')}</th>
            <th scope="col" className="text-end">
              {t('backOffice.cols.tnd')}
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.ref}>
              <td className="whitespace-nowrap text-zinc-300">{f.dateTime(row.when)}</td>
              <td>
                <Tag tone={eventTone[row.event]}>{t(`backOffice.ledger.events.${row.event}`)}</Tag>
              </td>
              <td>{row.details}</td>
              <td className="text-zinc-300">{row.by}</td>
              <td className="text-zinc-400">{row.ref}</td>
              <td className={cn('text-end', row.amount === undefined ? 'text-zinc-600' : row.pending ? 'text-zinc-400' : 'font-extrabold')}>
                {row.amount === undefined ? '—' : f.amount(row.amount, { signed: !row.pending && !row.unsigned })}
              </td>
            </tr>
          ))}
          {rows.length === 0 && (
            <tr>
              <td colSpan={6} className="text-center text-zinc-400">
                {t('backOffice.noMatch')}
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </Card>
  )
}

/** Lock line under every ledger. */
export function LedgerNote({ children }: { children: ReactNode }) {
  return (
    <p className="flex items-center gap-2 text-sm text-zinc-400">
      <Icon name="lock" size={16} className="shrink-0" />
      {children}
    </p>
  )
}
