import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSession } from '@/features/auth/session'
import { useWallet } from '@/features/player/wallet'
import { useFormat } from '@/i18n/useFormat'
import { BRAND } from '@/shared/config'
import { cn } from '@/shared/lib/cn'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { Segmented } from '@/shared/ui/Choice'
import { Icon } from '@/shared/ui/Icon'
import { press } from '@/shared/ui/styles'
import { Tag } from '@/shared/ui/Tag'
import { useBetSlip, type SlipMode } from './slip'

export type { Selection } from './slip'

/** The bet slip: picks from any price on the page, the stake, and Place bet. Two or more picks add the Singles/Multiple switch and quick stakes. */
export function BetSlip() {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useWallet()
  const { data: session } = useSession()
  const slip = useBetSlip()
  const { selections, totals } = slip
  // A page holds two slips (the desktop column and the phone sheet), so ids must be unique.
  const titleId = useId()
  const stakeErrorId = useId()

  return (
    <Card aria-labelledby={titleId} className="overflow-hidden">
      <div className="flex items-center gap-2.5 bg-ink px-5 py-4">
        <h2 id={titleId} className="font-display text-26 font-black uppercase leading-none">
          {t('player.bet.slip')}
        </h2>
        <span className="flex size-6 items-center justify-center rounded-full bg-brand text-xs font-extrabold">{selections.length}</span>
        {selections.length > 0 && (
          <button type="button" onClick={() => slip.clear()} className="ms-auto text-sm font-bold text-zinc-300 underline hover:text-white">
            {t('player.bet.clearAll')}
          </button>
        )}
      </div>
      <div className="flex flex-col gap-3 p-4">
        {slip.justPlaced.length > 0 && (
          <Alert tone="success" title={t('player.bet.placed')}>
            {slip.justPlaced.join(' · ')} ·{' '}
            <Link to="/my-bets" className="font-bold underline">
              {t('player.shell.myBets')}
            </Link>
          </Alert>
        )}
        {selections.length === 0 ? (
          <p className="rounded-xl border border-dashed border-zinc-700 px-4 py-6 text-center text-15 text-zinc-400">{t('player.bet.empty')}</p>
        ) : (
          <>
            {selections.length > 1 && (
              <Segmented
                label={t('player.bet.slipType')}
                value={slip.mode}
                onChange={(mode) => slip.setMode(mode as SlipMode)}
                options={[
                  { value: 'singles', label: t('player.bet.singles') },
                  { value: 'multiple', label: t('player.bet.multiple') },
                ]}
              />
            )}
            <ul className="flex flex-col gap-2">
              {selections.map((s) => (
                <li key={s.outcomeId} className="flex items-start gap-3 rounded-xl border border-zinc-800 bg-surface-2 px-3.5 py-3">
                  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className="flex items-center gap-2 text-15 font-bold">
                      {s.pick}
                      {s.live && (
                        <Tag tone="brand" small>
                          {t('player.bet.live')}
                        </Tag>
                      )}
                    </span>
                    <span className="text-xs text-zinc-400">{s.market}</span>
                    <span className="truncate text-13 text-zinc-300">{s.event}</span>
                  </span>
                  <span className="flex flex-col items-end gap-1">
                    <span className="text-17 font-extrabold tabular-nums">{f.amount(s.oddsCenti / 100, { digits: 2 })}</span>
                    {s.changed && (
                      <Tag tone="light" small>
                        {t('player.bet.oddsChanged')}
                      </Tag>
                    )}
                  </span>
                  {/* 44px to tap; the negative margins keep the cross where the 18px icon sat. */}
                  <button
                    type="button"
                    aria-label={t('player.bet.remove', { pick: s.pick })}
                    onClick={() => slip.remove(s.outcomeId)}
                    className="-my-2.5 -me-3.5 flex size-11 shrink-0 items-center justify-center text-zinc-400 hover:text-white"
                  >
                    <Icon name="x" size={18} />
                  </button>
                </li>
              ))}
            </ul>
            <label className="flex flex-col gap-2 text-sm font-bold text-zinc-300">
              {totals.multiple ? t('player.bet.stakeMultiple', { n: selections.length }) : selections.length > 1 ? t('player.bet.stakeEach') : t('player.bet.stake')}
              <span
                className={cn(
                  'flex h-14 items-center rounded-xl border bg-ground px-4 focus-within:ring-2 focus-within:ring-brand-light/60',
                  slip.error ? 'border-brand-light' : 'border-zinc-700',
                )}
              >
                <input
                  inputMode="decimal"
                  value={slip.stakeText}
                  onChange={(event) => slip.setStake(event.target.value)}
                  aria-invalid={slip.error ? true : undefined}
                  aria-describedby={slip.error ? stakeErrorId : undefined}
                  className="min-w-0 flex-1 bg-transparent text-xl font-extrabold text-white outline-none"
                />
                <span className="text-sm font-extrabold text-zinc-400">{t('common.tnd')}</span>
              </span>
            </label>
            {slip.error && (
              <p id={stakeErrorId} role="alert" className="-mt-1.5 text-sm font-semibold text-brand-light">
                {t(slip.error, { brand: BRAND })}
              </p>
            )}
            {selections.length > 1 && (
              <div role="group" aria-label={t('player.bet.addToStake')} className="grid grid-cols-4 gap-2">
                {[5, 10, 25, 50].map((n) => (
                  <button
                    key={n}
                    type="button"
                    onClick={() => slip.addStake(n)}
                    className={cn('flex h-[46px] items-center justify-center rounded-xl border border-zinc-800 bg-surface-2 text-15 font-extrabold text-white active:bg-zinc-700', press)}
                  >
                    +{n}
                  </button>
                ))}
              </div>
            )}
            <dl className="flex flex-col gap-1.5 text-sm tabular-nums">
              {totals.multiple && (
                <div className="flex justify-between">
                  <dt className="text-zinc-400">{t('player.bet.totalOdds')}</dt>
                  <dd className="font-extrabold">{f.amount(totals.totalOdds, { digits: 2 })}</dd>
                </div>
              )}
              {selections.length > 1 && (
                <div className="flex justify-between">
                  <dt className="text-zinc-400">{t('player.bet.totalStake')}</dt>
                  <dd className="font-extrabold">{f.money(totals.totalStake, { cents: true })}</dd>
                </div>
              )}
              <div className="flex items-baseline justify-between gap-3 pt-1">
                <dt className="font-bold text-white">{t('player.bet.potentialReturn')}</dt>
                <dd className="font-display text-32 font-black leading-none">{f.money(totals.potentialReturn, { cents: true })}</dd>
              </div>
            </dl>
            {wallet.loaded && totals.potentialReturn > wallet.monthlyLeft && (
              <p className="text-sm text-amber-300">{t('player.bet.canStillWin', { amount: f.money(wallet.monthlyLeft, { cents: true }) })}</p>
            )}
            {session === null ? (
              <>
                <Link to="/login" className={buttonClass({ size: 'xl' })}>
                  {t('player.bet.logInToBet')}
                </Link>
                <p className="text-center text-sm text-zinc-400">
                  {t('common.newHere')}{' '}
                  <Link to="/signup" className="font-bold text-brand-light">
                    {t('common.joinNow')}
                  </Link>
                </p>
              </>
            ) : (
              <>
                <Button size="xl" onClick={slip.place} disabled={slip.placing}>
                  {slip.placing ? t('player.bet.placing') : t('player.bet.place', { amount: f.money(totals.totalStake, { cents: true }) })}
                </Button>
                {/* The server waits the in-play delay before it checks a live slip again. */}
                {slip.placing && slip.live && <p className="text-center text-sm text-zinc-400">{t('player.bet.liveDelay')}</p>}
              </>
            )}
            {selections.length > 1 && (
              <p className="text-center text-xs text-zinc-400">
                {t('player.bet.acceptChanges')} ·{' '}
                {/* The "Accept odds changes" switch lives in My bets' Bet settings. */}
                <Link to="/my-bets" className="underline hover:text-white">
                  {t('player.bet.settings')}
                </Link>
              </p>
            )}
          </>
        )}
      </div>
    </Card>
  )
}
