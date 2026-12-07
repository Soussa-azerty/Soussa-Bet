import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { useRequestCode } from '@/features/player/codes'
import { useCashbackStatus, useMe } from '@/features/player/account'
import { useCreateWithdrawal } from '@/features/player/payments'
import { useWallet } from '@/features/player/wallet'
import { useFormat } from '@/i18n/useFormat'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { AmountField } from '@/shared/ui/Fields'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { eyebrow } from '@/shared/ui/styles'
import { MethodCard, SummaryLine, WalletHeader, WalletTabs } from './Wallet'

type Method = 'cash' | 'card' | 'mobile' | 'bank'

/** Wallet · Withdraw: warns before confirming that a withdrawal (or a cash-out code) cancels the day's cashback (brief §04). */
export default function WithdrawPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useWallet()
  const me = useMe().data
  const cashback = useCashbackStatus().data
  const counter = me ? `${me.counter.id} · ${me.counter.name}` : ''
  const navigate = useNavigate()
  const [method, setMethod] = useState<Method>('cash')
  const [text, setText] = useState('200')
  const [error, setError] = useState<ReturnType<typeof amountError>>(null)
  const [done, setDone] = useState<number | null>(null)
  const request = useRequestCode()
  const send = useCreateWithdrawal()
  const failure = method === 'cash' ? request.error : send.error
  // One Idempotency-Key per code or withdrawal asked for, kept if the same request is retried.
  const [key, setKey] = useState(() => crypto.randomUUID())
  const amount = f.parse(text)
  const shown = Number.isFinite(amount) ? amount : 0
  const options: Array<{ key: Method; icon: IconName; title: string; detail: string; line: string }> = [
    {
      key: 'cash',
      icon: 'store',
      title: t('player.wallet.withdraw.cash'),
      detail: t('player.wallet.withdraw.cashDetail', { counter }),
      line: t('player.wallet.withdraw.cashAt', { counter }),
    },
    {
      key: 'card',
      icon: 'card',
      title: t('player.wallet.methods.card'),
      detail: t('player.wallet.withdraw.cardEnding'),
      line: `${t('player.wallet.methods.card')} · ${t('player.wallet.withdraw.cardEnding')}`,
    },
    { key: 'mobile', icon: 'phone', title: t('player.wallet.methods.mobile'), detail: '[Mobile provider]', line: t('player.wallet.methods.mobile') },
    { key: 'bank', icon: 'bank', title: t('player.wallet.methods.bank'), detail: t('player.wallet.withdraw.toBank'), line: t('player.wallet.methods.bank') },
  ]
  const chosen = options.find((o) => o.key === method) ?? options[0]!
  const type = (value: string) => {
    setText(value)
    setError(null)
    setDone(null)
    setKey(crypto.randomUUID())
  }

  // Cash goes through a code shown at the counter; the other methods go to the payment provider, held until it pays out.
  const submit = (event: FormEvent) => {
    event.preventDefault()
    // Before the balance has loaded, the server's INSUFFICIENT_FUNDS is the check.
    const problem = amountError(amount, wallet.loaded ? wallet.withdrawable : Infinity)
    setError(problem)
    if (problem) return
    if (method === 'cash') {
      // One code at a time: with one already waiting, show it.
      const waiting = (e: unknown) => e instanceof ApiError && (e.details as { reason?: string } | undefined)?.reason === 'CODE_ACTIVE'
      request.mutate(
        { amountMillimes: toMillimes(amount), key },
        { onSuccess: () => navigate('/wallet/cash-out-code'), onError: (e) => waiting(e) && navigate('/wallet/cash-out-code') },
      )
      return
    }
    send.mutate({ method, amountMillimes: toMillimes(amount), key }, { onSuccess: () => setDone(amount) })
  }

  return (
    <div className="flex w-full flex-col gap-3 px-4 pb-14 pt-3.5 sm:px-6 md:gap-[22px] lg:pt-8 2xl:px-10">
      {/* Phones get a compact header; the full wallet header from md up. */}
      <div className="flex flex-col gap-3 md:hidden">
        {/* 44px tall to tap; the negative margins keep the text where the 20px link sat. */}
        <Link to="/wallet" className="-my-3 inline-flex min-h-11 items-center gap-1 self-start text-sm font-bold text-zinc-300">
          <Icon name="chevronLeft" size={16} />
          {t('player.wallet.title')}
        </Link>
        <div className="flex items-end justify-between gap-2">
          <h1 className="font-display text-46 font-black uppercase leading-[0.9]">{t('player.wallet.tabs.withdraw')}</h1>
          <span className="flex flex-col items-end">
            <span className="text-11 font-extrabold uppercase tracking-[1.2px] text-zinc-400">{t('player.wallet.withdrawable')}</span>
            <span className="text-17 font-extrabold tabular-nums">{f.money(wallet.withdrawable, { cents: true })}</span>
          </span>
        </div>
      </div>
      <WalletHeader bonusNote={t('player.wallet.bonusLocked')} highlightWithdrawable className="max-md:hidden" />
      <WalletTabs />

      <form noValidate onSubmit={submit} className="flex flex-wrap items-start gap-3 md:gap-6">
        <fieldset className="flex min-w-0 flex-[999_1_560px] flex-col gap-3.5">
          <legend className={`${eyebrow} mb-2 md:mb-3.5`}>{t('player.wallet.withdraw.where')}</legend>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-[repeat(auto-fill,minmax(260px,1fr))] sm:gap-3">
            {options.map((o) => (
              <MethodCard key={o.key} tile name="withdraw-method" icon={o.icon} title={o.title} detail={o.detail} checked={method === o.key} onChange={() => { setMethod(o.key); setKey(crypto.randomUUID()) }} />
            ))}
          </div>
          <p className="text-15 text-zinc-400 max-md:hidden">{t('player.wallet.withdraw.ownName')}</p>
        </fieldset>

        <Card aria-label={t('player.wallet.amountLabel')} className="flex min-w-0 flex-[1_1_360px] flex-col gap-3.5 max-md:border-0 max-md:bg-transparent md:p-[22px]">
          {done !== null && (
            <Alert tone="success" title={t('player.wallet.withdraw.done', { amount: f.money(done, { cents: true }) })}>
              {t('player.wallet.withdraw.doneBody', { method: chosen.line })}
            </Alert>
          )}
          {failure && <Alert tone="danger" title={t(errorKey(failure))} />}
          <AmountField label={t('player.wallet.deposit.amount')} value={text} onChange={(event) => type(event.target.value)} error={error && t(error)} />
          <QuickPicks
            label={t('player.wallet.quickAmounts')}
            // "All" lights up when the amount is everything there is to withdraw.
            value={amount === wallet.withdrawable ? 'all' : String(amount)}
            onChange={(value) => type(value === 'all' ? String(wallet.withdrawable) : value)}
            options={[
              { value: '50', label: '50' },
              { value: '100', label: '100' },
              { value: '200', label: '200' },
              { value: 'all', label: t('player.wallet.withdraw.all') },
            ]}
          />
          <span className="text-sm text-zinc-400">{t('player.wallet.withdraw.upTo', { amount: f.money(wallet.withdrawable, { cents: true }) })}</span>
          {/* Only while a withdrawal now would cost the player cashback (GET /cashback/status). */}
          {cashback?.withdrawalCancels && cashback.payoutAt && (
            <Alert tone="danger" icon="warning" title={t('player.wallet.withdraw.warnTitle')}>
              {t('player.wallet.withdraw.warnBody', {
                amount: f.amount(fromMillimes(cashback.pendingEstimateMillimes), { cents: true }),
                time: f.time(cashback.payoutAt),
              })}
            </Alert>
          )}
          <SummaryLine label={t('player.wallet.method')}>{chosen.line}</SummaryLine>
          <div className="flex items-baseline justify-between gap-3">
            <span className="font-bold">{t('player.wallet.withdraw.youReceive')}</span>
            <span className="font-display text-4xl font-black leading-none">{f.money(shown, { cents: true })}</span>
          </div>
          <Button type="submit" size="xl" disabled={request.isPending || send.isPending}>
            {method === 'cash' ? t('player.wallet.withdraw.getCode') : t('player.wallet.withdraw.submit', { amount: f.money(shown, { cents: true }) })}
          </Button>
          {method === 'cash' && <span className="text-center text-13 text-zinc-400">{t('player.wallet.withdraw.validFor')}</span>}
        </Card>
      </form>
    </div>
  )
}
