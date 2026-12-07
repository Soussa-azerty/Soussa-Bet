import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSafer, useSaferChange } from '@/features/player/account'
import { useFormat } from '@/i18n/useFormat'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { cn } from '@/shared/lib/cn'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { Confirm } from '@/shared/ui/Confirm'
import { AmountField, SelectField } from '@/shared/ui/Fields'
import { Icon, type IconName } from '@/shared/ui/Icon'

function Tool({ icon, title, summary, red = false, open = false, children }: { icon: IconName; title: string; summary: string; red?: boolean; open?: boolean; children: ReactNode }) {
  return (
    <details open={open} className="group border-t border-line first:border-t-0">
      <summary className="flex min-h-[76px] cursor-pointer list-none items-center gap-4 px-4 py-3 hover:bg-surface-2 sm:px-5 [&::-webkit-details-marker]:hidden">
        <span className={cn('flex size-11 shrink-0 items-center justify-center rounded-[10px]', red ? 'bg-brand' : 'bg-line')}>
          <Icon name={icon} size={22} />
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="text-lg font-bold">{title}</span>
          <span className="text-sm text-zinc-400">{summary}</span>
        </span>
        <Icon name="chevronDown" size={20} className="shrink-0 transition-transform group-open:rotate-180" />
      </summary>
      <div className="flex flex-col gap-3.5 px-4 pb-[22px] sm:pe-5 sm:ps-20">{children}</div>
    </details>
  )
}

type LossPeriod = 'day' | 'week' | 'month'
type BreakLength = 'day' | 'week' | 'month'
type ExclusionLength = 'six' | 'year' | 'five'

const breakLengths = { day: '24h', week: '7d', month: '30d' } as const satisfies Record<BreakLength, string>
const exclusionMonths: Record<ExclusionLength, number> = { six: 6, year: 12, five: 60 }


/**
 * Safer gambling keeps exactly: loss limit, reality check, take a break (24 h / 7 d / 30 d), self-exclusion (6 months+), support.
 * No deposit limits and no session timer (brief §04). Only "Take a break" is designed open; the other panels are minimal.
 */
export default function SaferGamblingPage() {
  const { t } = useTranslation()
  const f = useFormat()
  // Every setting is the server's (it enforces them, spec §5.10); a looser loss limit waits 24 hours there.
  const safer = useSafer().data
  const change = useSaferChange()
  const [lossPeriod, setLossPeriod] = useState<LossPeriod>('day')
  const [lossText, setLossText] = useState('')
  const [lossError, setLossError] = useState<ReturnType<typeof amountError>>(null)
  const lossLimit = safer?.lossLimit ? { amount: fromMillimes(safer.lossLimit.amountMillimes), period: safer.lossLimit.period } : null
  const pending = safer?.pending
  const reminder = String(safer?.realityCheckMinutes ?? 60)
  const [breakLength, setBreakLength] = useState<BreakLength>('day')
  const breakUntil = safer?.breakUntil ?? null
  const [exclusion, setExclusion] = useState<ExclusionLength>('six')
  const excludedUntil = safer?.excludedUntil ?? null

  const setLoss = () => {
    const amount = f.parse(lossText)
    const problem = amountError(amount)
    setLossError(problem)
    if (!problem) change.mutate({ path: 'loss-limit', body: { period: lossPeriod, amountMillimes: toMillimes(amount) } })
  }
  const breakFor = t(`account.safer.break.adjectives.${breakLength}`)

  return (
    <>
      <PlayerTitle title={t('account.nav.safer')} intro={t('account.safer.intro')} />
      {change.error && <Alert tone="danger" title={t(errorKey(change.error))} />}
      {breakUntil && (
        <Alert tone="success" title={t('account.safer.break.started')}>
          {t('account.safer.break.until', { date: f.dateTime(breakUntil) })}
        </Alert>
      )}
      {excludedUntil && (
        <Alert tone="success" title={t('account.safer.exclusion.started')}>
          {t('account.safer.exclusion.until', { date: f.date(excludedUntil) })}
        </Alert>
      )}
      <Card className="overflow-hidden">
        <Tool
          icon="trendDown"
          title={t('account.safer.loss.title')}
          summary={
            lossLimit
              ? t('account.safer.loss.current', { amount: f.money(lossLimit.amount, { cents: true }), period: t(`account.safer.loss.periods.${lossLimit.period}`) })
              : t('account.safer.loss.summary')
          }
        >
          <p className="text-sm text-zinc-400">{t('account.safer.loss.body')}</p>
          <div className="grid gap-3 sm:grid-cols-2">
            <SelectField label={t('account.safer.loss.period')} value={lossPeriod} onChange={(event) => setLossPeriod(event.target.value as LossPeriod)}>
              <option value="day">{t('account.safer.loss.periods.day')}</option>
              <option value="week">{t('account.safer.loss.periods.week')}</option>
              <option value="month">{t('account.safer.loss.periods.month')}</option>
            </SelectField>
            <AmountField
              label={t('account.safer.loss.amount')}
              size="md"
              plainLabel
              placeholder="0"
              value={lossText}
              onChange={(event) => {
                setLossText(event.target.value)
                setLossError(null)
              }}
              error={lossError && t(lossError)}
            />
          </div>
          {pending && (
            <p className="text-sm text-zinc-300">
              {pending.amountMillimes === null
                ? t('account.safer.loss.removalPending', { date: f.dateTime(pending.from) })
                : t('account.safer.loss.pending', { amount: f.money(fromMillimes(pending.amountMillimes), { cents: true }), date: f.dateTime(pending.from) })}
            </p>
          )}
          {lossLimit && change.isSuccess && (
            <Alert tone="success" title={t('account.safer.loss.done')}>
              {t('account.safer.loss.current', { amount: f.money(lossLimit.amount, { cents: true }), period: t(`account.safer.loss.periods.${lossLimit.period}`) })}
            </Alert>
          )}
          <Button className="self-start" onClick={setLoss}>
            {t('account.safer.loss.set')}
          </Button>
        </Tool>
        <Tool icon="clock" title={t('account.safer.reality.title')} summary={t('account.safer.reality.summary', { n: reminder })}>
          <p className="text-sm text-zinc-400">{t('account.safer.reality.body')}</p>
          <ChipGroup
            label={t('account.safer.reality.every')}
            value={reminder}
            onChange={(m) => change.mutate({ path: 'reality-check', body: { minutes: Number(m) } })}
            options={['30', '60', '120'].map((m) => ({ value: m, label: t('account.safer.reality.minutes', { n: m }) }))}
          />
        </Tool>
        <Tool icon="pause" title={t('account.safer.break.title')} summary={t('account.safer.break.summary')} red open>
          <p aria-hidden="true" className="-mb-1 text-15 font-bold">
            {t('account.safer.break.length')}
          </p>
          <ChipGroup
            dots
            label={t('account.safer.break.length')}
            value={breakLength}
            onChange={(value) => setBreakLength(value as BreakLength)}
            options={(['day', 'week', 'month'] as const).map((key) => ({ value: key, label: t(`account.safer.break.lengths.${key}`) }))}
          />
          <p className="text-sm text-zinc-400">{t('account.safer.break.body')}</p>
          <Confirm
            title={t('account.safer.break.confirmTitle', { length: breakFor })}
            body={t('account.safer.break.confirmBody', { period: t(`account.safer.break.lengths.${breakLength}`) })}
            confirm={t('account.safer.break.confirm')}
            dismiss={t('account.safer.notNow')}
            onConfirm={() => change.mutate({ path: 'break', body: { length: breakLengths[breakLength] } })}
            className={buttonClass({ size: 'lg' }, 'self-start max-sm:self-stretch')}
          >
            {t('account.safer.break.start', { length: breakFor })}
          </Confirm>
        </Tool>
        <Tool icon="ban" title={t('account.safer.exclusion.title')} summary={t('account.safer.exclusion.summary')} red>
          <p className="text-sm text-zinc-400">{t('account.safer.exclusion.body')}</p>
          <ChipGroup
            label={t('account.safer.exclusion.length')}
            value={exclusion}
            onChange={(value) => setExclusion(value as ExclusionLength)}
            options={(['six', 'year', 'five'] as const).map((key) => ({ value: key, label: t(`account.safer.exclusion.lengths.${key}`) }))}
          />
          <Confirm
            title={t('account.safer.exclusion.confirmTitle')}
            body={t('account.safer.exclusion.confirmBody')}
            confirm={t('account.safer.exclusion.start')}
            dismiss={t('account.safer.notNow')}
            onConfirm={() => change.mutate({ path: 'self-exclusion', body: { months: exclusionMonths[exclusion] } })}
            className={buttonClass({ variant: 'outline' }, 'self-start')}
          >
            {t('account.safer.exclusion.start')}
          </Confirm>
        </Tool>
        <Tool icon="heart" title={t('account.safer.support.title')} summary={t('account.safer.support.summary')}>
          <p className="text-sm text-zinc-400">{t('account.safer.support.body')}</p>
          <p className="font-bold">[SUPPORT LINE]</p>
        </Tool>
      </Card>
    </>
  )
}
