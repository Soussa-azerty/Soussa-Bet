import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useCreateDeposit } from '@/features/player/payments'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { leaveTo } from '@/shared/lib/leave'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { AmountField } from '@/shared/ui/Fields'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { eyebrow } from '@/shared/ui/styles'
import { StatusDot } from '@/shared/ui/Tag'
import { MethodCard, SummaryLine, WalletHeader, WalletTabs } from './Wallet'

type Method = 'card' | 'eWallet' | 'mobile' | 'bank' | 'voucher'
const methods: Array<{ key: Method; icon: IconName; detail?: string }> = [
  { key: 'card', icon: 'card', detail: '[Card networks]' },
  { key: 'eWallet', icon: 'wallet', detail: '[E-wallet provider]' },
  { key: 'mobile', icon: 'phone', detail: '[Mobile provider]' },
  { key: 'bank', icon: 'bank' },
  { key: 'voucher', icon: 'ticket', detail: '[Voucher provider]' },
]

/** Wallet · Deposit: balances, the daily cashback status, payment method and amount; paid on the provider's page, credited once it confirms. No deposit limits (brief §04). */
export default function DepositPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [method, setMethod] = useState<Method>('card')
  const [text, setText] = useState('50')
  const [error, setError] = useState<ReturnType<typeof amountError>>(null)
  const open = useCreateDeposit()
  // One Idempotency-Key per deposit asked for, kept if the same request is retried.
  const [key, setKey] = useState(() => crypto.randomUUID())
  const amount = f.parse(text)
  const shown = Number.isFinite(amount) ? amount : 0
  const type = (value: string) => {
    setText(value)
    setError(null)
    setKey(crypto.randomUUID())
  }

  // The provider's page takes the payment, then sends the player back to /wallet/deposits/:ref.
  const submit = (event: FormEvent) => {
    event.preventDefault()
    const problem = amountError(amount)
    setError(problem)
    if (problem) return
    open.mutate({ method, amountMillimes: toMillimes(amount), key }, { onSuccess: (deposit) => leaveTo(deposit.redirectUrl) })
  }

  return (
    <div className="flex w-full flex-col gap-[22px] px-4 pb-14 pt-4 sm:px-6 lg:pt-8 2xl:px-10">
      <WalletHeader bonusNote={t('player.wallet.bonusWager')} />

      <section aria-labelledby="cashback" className="flex flex-wrap items-center gap-x-6 gap-y-4 rounded-[18px] border border-zinc-800 bg-surface px-[22px] py-[18px]">
        <span className="flex size-12 shrink-0 items-center justify-center rounded-xl bg-brand">
          <Icon name="transfers" size={24} />
        </span>
        <div className="flex flex-[1_1_360px] flex-col gap-1">
          <h2 id="cashback" className="text-13 font-extrabold uppercase tracking-[1.6px] text-brand-light">
            {t('player.casino.dailyCashback')}
          </h2>
          <span className="text-lg font-bold">{t('player.wallet.cashbackLine')}</span>
          <span className="text-sm text-zinc-400">{t('player.wallet.cashbackRule')}</span>
        </div>
        <div className="flex flex-col items-end gap-1.5 max-sm:items-start">
          <span className="inline-flex items-center gap-2 rounded-full bg-success-tint px-2.5 py-1 text-sm font-bold text-green-400">
            <StatusDot tone="on" />
            {t('player.wallet.onTrack')}
          </span>
          <span className="text-15 text-zinc-200">{t('player.wallet.pending')}</span>
        </div>
      </section>

      <WalletTabs />

      <form noValidate onSubmit={submit} className="flex flex-wrap items-start gap-6">
        <fieldset className="flex min-w-0 flex-[999_1_560px] flex-col gap-3.5">
          <legend className={`${eyebrow} mb-3.5`}>{t('player.wallet.deposit.method')}</legend>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(min(230px,100%),1fr))] gap-3">
            {methods.map((m) => (
              <MethodCard
                key={m.key}
                name="deposit-method"
                icon={m.icon}
                title={t(`player.wallet.methods.${m.key}`)}
                detail={m.detail ?? t('player.wallet.deposit.fromBank')}
                checked={method === m.key}
                onChange={() => {
                  setMethod(m.key)
                  setKey(crypto.randomUUID())
                }}
              />
            ))}
          </div>
          <p className="text-15 text-zinc-400">{t('player.wallet.deposit.ownName')}</p>
        </fieldset>

        <Card aria-label={t('player.wallet.amountLabel')} className="flex min-w-0 flex-[1_1_340px] flex-col gap-3.5 p-[22px]">
          {open.error && <Alert tone="danger" title={t(errorKey(open.error))} />}
          <AmountField label={t('player.wallet.deposit.amount')} value={text} onChange={(event) => type(event.target.value)} error={error && t(error)} />
          <QuickPicks
            label={t('player.wallet.quickAmounts')}
            value={String(amount)}
            onChange={type}
            options={['20', '50', '100', '200'].map((v) => ({ value: v, label: v }))}
          />
          <span className="text-sm text-zinc-400">{t('player.wallet.deposit.perDeposit')}</span>
          <SummaryLine label={t('player.wallet.method')}>{t(`player.wallet.methods.${method}`)}</SummaryLine>
          <div className="flex items-baseline justify-between gap-3">
            <span className="font-bold">{t('player.wallet.deposit.youDeposit')}</span>
            <span className="font-display text-4xl font-black leading-none">{f.money(shown, { cents: true })}</span>
          </div>
          <Button type="submit" size="xl" disabled={open.isPending || open.isSuccess}>
            {t('player.wallet.deposit.submit', { amount: f.money(shown, { cents: true }) })}
          </Button>
          <span className="text-center text-13 text-zinc-400">{t('player.wallet.deposit.secure')}</span>
        </Card>
      </form>
    </div>
  )
}
