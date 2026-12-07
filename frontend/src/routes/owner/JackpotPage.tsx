import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { newActionKey, useJackpotWeeks, useSaveJackpot, type JackpotWeek } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, CardHeader, ListRow } from '@/shared/ui/Card'
import { AmountField } from '@/shared/ui/Fields'
import { input, label } from '@/shared/ui/styles'

const isNextSaved = (e: unknown) => e instanceof ApiError && (e.details as { reason?: string } | undefined)?.reason === 'NEXT_SAVED'

/**
 * A week's two tiers: the amount now (paid once won, else grown with the week's share of the stakes, piece B), and who
 * won it where and when (a past week's unwon tier goes to the next stake).
 */
function Tiers({ week, past }: { week: JackpotWeek; past?: boolean }) {
  const { t } = useTranslation()
  const f = useFormat()
  return (
    <ul className="tabular-nums">
      {week.drops.map((d) => (
        <ListRow
          key={d.tier}
          title={t(`player.jackpotWin.${d.tier}`)}
          meta={
            d.wonBy
              ? t('owner.jackpot.wonBy', { player: d.wonBy, game: d.game ?? '—', at: d.wonAt ? f.dateTime(d.wonAt) : '' })
              : [t(past ? 'owner.jackpot.due' : 'owner.jackpot.notWon'), ...(d.currentMillimes === d.amountMillimes ? [] : [t('owner.jackpot.startedAt', { amount: f.money(fromMillimes(d.amountMillimes)) })])].join(' · ')
          }
          value={f.money(fromMillimes(d.currentMillimes), { cents: true })}
        />
      ))}
    </ul>
  )
}

function WeekCard({ title, week, empty }: { title: string; week?: JackpotWeek; empty?: string }) {
  const { t } = useTranslation()
  const f = useFormat()
  const id = useId()
  if (!week && !empty) return null
  return (
    <Card aria-labelledby={id} className="overflow-hidden">
      <CardHeader id={id} title={title}>
        {week && (
          <span className="text-sm text-zinc-400">
            {t('owner.jackpot.period', { from: f.dateTime(week.startsAt), to: f.dateTime(week.endsAt) })}
            {week.stakeShareBP > 0 && ` · ${t('owner.jackpot.weekShare', { share: f.percent(week.stakeShareBP / 100, 2) })}`}
          </span>
        )}
      </CardHeader>
      {week ? <Tiers week={week} /> : <p className="border-t border-line px-5 py-4 text-15 text-zinc-400">{empty}</p>}
    </Card>
  )
}

/**
 * The owner's weekly casino jackpot (spec 2026-11-28 §3): save a week (total, Minor share and, piece B, the share of
 * each stake it grows by); the running, next and past weeks.
 */
export default function JackpotPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const weeks = useJackpotWeeks().data
  const save = useSaveJackpot()
  const pastId = useId()
  const shareErrorId = useId()
  const stakeHintId = useId()
  const stakeErrorId = useId()
  const [total, setTotal] = useState('')
  const [percent, setPercent] = useState('25')
  const [stake, setStake] = useState('10')
  const [errors, setErrors] = useState<{ total?: string; percent?: string; stake?: string }>({})
  const [failed, setFailed] = useState<string | null>(null)
  const [done, setDone] = useState<JackpotWeek | null>(null)
  // One key per save, kept if the same save is retried after a lost connection (a new key would save the week after).
  const [actionKey, setActionKey] = useState<string | null>(null)
  const amount = f.parse(total)
  const share = Number(percent)
  const shareOk = Number.isInteger(share) && share >= 1 && share <= 99
  const totalMillimes = Number.isFinite(amount) && amount > 0 ? toMillimes(amount) : 0
  const minor = shareOk ? Math.floor((totalMillimes * share) / 100) : 0
  // The stake share in basis points: 0–10 %, two decimals at most.
  const stakeBP = Math.round(Number(stake) * 100)
  const stakeOk = stake.trim() !== '' && stakeBP >= 0 && stakeBP <= 1000 && Math.abs(Number(stake) * 100 - stakeBP) < 1e-6
  const startsAfter = weeks?.next ? null : weeks?.current?.endsAt

  const edit = () => {
    setDone(null)
    setFailed(null)
    setActionKey(null)
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const problem = amountError(amount)
    const next = {
      total: problem ? t(problem) : undefined,
      percent: shareOk ? undefined : t('owner.jackpot.percentError'),
      stake: stakeOk ? undefined : t('owner.jackpot.stakeShareError'),
    }
    setErrors(next)
    if (next.total || next.percent || next.stake) return
    const key = actionKey ?? newActionKey()
    setActionKey(key)
    save.mutate(
      { totalMillimes, minorPercent: share, stakeShareBP: stakeBP, key },
      {
        onSuccess: (week) => {
          setDone(week)
          setActionKey(null)
          setTotal('')
        },
        onError: (e) => setFailed(isNextSaved(e) ? t('owner.jackpot.nextSaved') : t(errorKey(e))),
      },
    )
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.jackpot')} />
      <PageBody>
        <p className="max-w-[720px] text-15 text-zinc-400">{t('owner.jackpot.intro')}</p>
        <div className="flex flex-wrap items-start gap-5">
          <Card className="min-w-0 flex-[999_1_460px]">
            <form noValidate onSubmit={submit} className="flex flex-col gap-[18px] p-[22px]">
              <h2 className="text-lg font-extrabold">{t('owner.jackpot.formTitle')}</h2>
              {done && <Alert tone="success" title={t('owner.jackpot.saved', { from: f.dateTime(done.startsAt), to: f.dateTime(done.endsAt) })} />}
              {failed && <Alert tone="danger" title={failed} />}
              <AmountField
                label={t('owner.jackpot.total')}
                value={total}
                onChange={(event) => {
                  setTotal(event.target.value)
                  edit()
                }}
                error={errors.total}
              />
              <div className="flex flex-col gap-2">
                <label className={label}>
                  {t('owner.jackpot.minorShare')}
                  <input
                    type="number"
                    inputMode="numeric"
                    min={1}
                    max={99}
                    value={percent}
                    onChange={(event) => {
                      setPercent(event.target.value)
                      edit()
                    }}
                    aria-invalid={errors.percent ? true : undefined}
                    aria-describedby={errors.percent ? shareErrorId : undefined}
                    className={input}
                  />
                </label>
                {errors.percent && (
                  <span id={shareErrorId} className="text-sm font-semibold text-brand-light">
                    {errors.percent}
                  </span>
                )}
              </div>
              <div className="flex flex-col gap-2">
                <label className={label}>
                  {t('owner.jackpot.stakeShare')}
                  <input
                    type="number"
                    inputMode="decimal"
                    min={0}
                    max={10}
                    step={0.01}
                    value={stake}
                    onChange={(event) => {
                      setStake(event.target.value)
                      edit()
                    }}
                    aria-invalid={errors.stake ? true : undefined}
                    aria-describedby={errors.stake ? `${stakeErrorId} ${stakeHintId}` : stakeHintId}
                    className={input}
                  />
                </label>
                <span id={stakeHintId} className="text-sm text-zinc-400">
                  {t('owner.jackpot.stakeShareHint')}
                </span>
                {errors.stake && (
                  <span id={stakeErrorId} className="text-sm font-semibold text-brand-light">
                    {errors.stake}
                  </span>
                )}
              </div>
              <p className="text-15 font-bold tabular-nums">
                {t('owner.jackpot.split', { minor: f.money(fromMillimes(minor)), major: f.money(fromMillimes(totalMillimes - minor)) })}
              </p>
              <p className="text-sm text-zinc-400">{startsAfter ? t('owner.jackpot.startsAfter', { date: f.dateTime(startsAfter) }) : t('owner.jackpot.startsNow')}</p>
              <Button type="submit" size="lg" disabled={save.isPending} className="self-start">
                {t('owner.jackpot.save')}
              </Button>
            </form>
          </Card>
          <div className="flex min-w-0 flex-[1_1_360px] flex-col gap-5">
            <WeekCard title={t('owner.jackpot.current')} week={weeks?.current} empty={weeks ? t('owner.jackpot.none') : undefined} />
            <WeekCard title={t('owner.jackpot.next')} week={weeks?.next} />
          </div>
        </div>
        <Card aria-labelledby={pastId} className="overflow-hidden">
          <CardHeader id={pastId} title={t('owner.jackpot.past')} />
          {weeks?.past.length ? (
            weeks.past.map((week) => (
              <div key={week.startsAt} className="border-t border-line">
                <p className="px-5 pt-3 text-sm font-bold text-zinc-400">{t('owner.jackpot.period', { from: f.dateTime(week.startsAt), to: f.dateTime(week.endsAt) })}</p>
                <Tiers week={week} past />
              </div>
            ))
          ) : (
            <p className="border-t border-line px-5 py-4 text-15 text-zinc-400">{t('owner.jackpot.noPast')}</p>
          )}
        </Card>
      </PageBody>
    </>
  )
}
