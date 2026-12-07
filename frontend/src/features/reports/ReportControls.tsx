import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/shared/lib/cn'
import { downloadCsv, type CsvRow } from '@/shared/lib/csv'
import { Button } from '@/shared/ui/Button'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Icon } from '@/shared/ui/Icon'
import { today, useReportPeriod, type FixedPeriod } from './usePeriod'

export type ReportPeriod = FixedPeriod

const selectLook = 'h-[42px] cursor-pointer rounded-[11px] border border-zinc-700 bg-surface px-3 text-15 text-zinc-100'

/**
 * Period picker (the fixed periods and Custom From–To dates, kept in the page's URL: the page reads the same with
 * useReportPeriod), an optional second filter, and export, on the end side of report headers. Custom dates go to the
 * page only when the end isn't before the start nor after today. Export saves what `csv` returns, header row first, or
 * downloads the server's file at `csv.url` (every row, not only the page shown). `onChange` runs after a new period.
 */
export function ReportControls({
  periods = ['last14', 'today', 'thisMonth'],
  onChange,
  filter,
  exportLabel,
  csv,
}: {
  periods?: ReportPeriod[]
  onChange?: () => void
  /** Second picker (admins, staff); leave out where the report has none. */
  filter?: { label: string; all: string; options: string[]; value: string; onChange: (value: string) => void }
  exportLabel?: string
  csv: { name: string; rows: () => CsvRow[] } | { url: string }
}) {
  const { t } = useTranslation()
  const { period, range, setPeriod, setCustom } = useReportPeriod(periods[0])
  // The dates being typed: they reach the URL (and the page) once they make a period.
  const [draft, setDraft] = useState<{ from: string; to: string } | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const dates = draft ?? { from: range.from ?? today(), to: range.to ?? today() }

  const pick = (value: string) => {
    setProblem(null)
    if (value === 'custom') {
      setDraft(dates)
      return
    }
    setDraft(null)
    setPeriod(value as ReportPeriod)
    onChange?.()
  }
  const edit = (next: { from: string; to: string }) => {
    setDraft(next)
    if (!next.from || !next.to) return
    const refusal = next.to < next.from ? t('common.validation.period') : next.to > today() ? t('backOffice.periodFuture') : null
    setProblem(refusal)
    if (refusal) return
    setCustom(next)
    onChange?.()
  }
  const custom = period === 'custom' || draft !== null

  return (
    <>
      <label className="flex items-center gap-2 text-sm text-zinc-400">
        {t('backOffice.period')}
        <select value={custom ? 'custom' : period} onChange={(event) => pick(event.target.value)} className={selectLook}>
          {periods.map((p) => (
            <option key={p} value={p}>
              {t(`backOffice.periods.${p}`)}
            </option>
          ))}
          <option value="custom">{t('backOffice.periods.custom')}</option>
        </select>
      </label>
      {custom && (
        <div className="flex flex-wrap items-center gap-2">
          {(['from', 'to'] as const).map((end) => (
            <label key={end} className="flex items-center gap-2 text-sm text-zinc-400">
              {t(end === 'from' ? 'backOffice.fromDate' : 'backOffice.toDate')}
              <input
                type="date"
                value={dates[end]}
                max={today()}
                aria-invalid={problem ? true : undefined}
                onChange={(event) => edit({ ...dates, [end]: event.target.value })}
                className={cn(selectLook, 'cursor-text [color-scheme:dark]')}
              />
            </label>
          ))}
          <span aria-live="polite" className="text-sm font-semibold text-brand-light">
            {problem}
          </span>
        </div>
      )}
      {filter && (
        <label className="flex items-center gap-2 text-sm text-zinc-400">
          {filter.label}
          <select value={filter.value} onChange={(event) => filter.onChange(event.target.value)} className={cn(selectLook, 'min-w-[200px]')}>
            <option value="">{filter.all}</option>
            {filter.options.map((option) => (
              <option key={option}>{option}</option>
            ))}
          </select>
        </label>
      )}
      {'url' in csv ? (
        <a href={csv.url} download className={buttonClass({ variant: 'outline' })}>
          <Icon name="download" size={16} />
          {exportLabel ?? t('backOffice.exportCsv')}
        </a>
      ) : (
        <Button variant="outline" onClick={() => downloadCsv(csv.name, csv.rows())}>
          <Icon name="download" size={16} />
          {exportLabel ?? t('backOffice.exportCsv')}
        </Button>
      )}
    </>
  )
}
