import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useCancelCode, useCurrentCode, useResendCode } from '@/features/player/codes'
import { useCashbackStatus, useMe } from '@/features/player/account'
import { useWallet } from '@/features/player/wallet'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { Alert } from '@/shared/ui/Alert'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { Confirm } from '@/shared/ui/Confirm'
import { Mascot } from '@/shared/ui/Logo'
import { eyebrow, press } from '@/shared/ui/styles'
import { WalletTabs } from './Wallet'

/**
 * Wallet · Cash-out code: the player's waiting code (GET /cash-out-codes/current), where to collect it, and the cashback
 * it costs (brief §04). The server keeps only a hash, so the digits show only after asking for the code or a resend.
 * Desktop design; it stacks on phones. Without a code (none asked for, or just cancelled) it points back to Withdraw.
 */
export default function CashOutCodePage() {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useWallet()
  const me = useMe().data
  const myCounter = me ? `${me.counter.id} · ${me.counter.name}` : ''
  // Masked like the password-reset answer: the last three digits only.
  const mobile = `+216 •• ••• ${me?.mobile.slice(-3) ?? '•••'}`
  const current = useCurrentCode()
  const cashback = useCashbackStatus().data
  const resend = useResendCode()
  const cancel = useCancelCode()
  const code = current.data
  const [resent, setResent] = useState(false)
  const [cancelled, setCancelled] = useState<number | null>(null)
  // One Idempotency-Key per cancel, kept if the same cancel is retried.
  const [cancelKey, setCancelKey] = useState(() => crypto.randomUUID())
  const failed = current.error ?? resend.error ?? cancel.error

  const shell = (body: ReactNode) => (
    <div className="flex w-full flex-col gap-[22px] px-4 pb-14 pt-4 sm:px-6 lg:pt-8 2xl:px-10">
      <h1 className="font-display text-46 font-black uppercase leading-[0.9] lg:text-72">{t('player.wallet.title')}</h1>
      <WalletTabs />
      {failed && <Alert tone="danger" title={t(errorKey(failed))} />}
      {body}
    </div>
  )

  if (current.isPending) return shell(null)
  if (!code)
    return shell(
      <>
        {cancelled !== null && (
          <Alert tone="success" title={t('player.wallet.code.cancelled')}>
            {t('player.wallet.code.cancelledBody', { amount: f.money(cancelled, { cents: true }) })}
          </Alert>
        )}
        <Card className="flex flex-col items-start gap-3.5 p-[22px]">
          <h2 className="text-xl font-extrabold">{t('player.wallet.code.none')}</h2>
          <p className="text-15 text-zinc-400">{t('player.wallet.code.noneBody', { counter: myCounter })}</p>
          <Link to="/wallet/withdraw" className={buttonClass({ size: 'lg' })}>
            {t('player.wallet.withdraw.getCode')}
          </Link>
        </Card>
      </>,
    )

  const amount = fromMillimes(code.amountMillimes)
  const counter = `${code.counter.id} · ${code.counter.name}`
  // The code request is a withdrawal: it cancels the payout whose 24 hours it falls in, the next one (GET /cashback/status).
  const payoutAt = cashback?.payoutAt
  const noCashbackDay = payoutAt && Date.parse(code.createdAt) > Date.parse(payoutAt) - 86_400_000 ? payoutAt : null
  const details = [
    { label: t('player.wallet.code.amount'), value: f.money(amount, { cents: true }), look: 'font-display text-34 font-black leading-none' },
    { label: t('player.wallet.code.collectAt'), value: counter, look: 'text-lg font-extrabold' },
    { label: t('player.wallet.code.requested'), value: f.dateTime(code.createdAt), look: 'font-bold' },
    { label: t('player.wallet.code.validUntil'), value: f.dateTime(code.expiresAt), look: 'font-bold' },
  ]

  return shell(
    <>
      <Alert tone="success" title={resent ? t('player.wallet.code.resent') : t('player.wallet.code.ready')}>
        {code.code ? t('player.wallet.code.sms', { mobile: ltr(mobile) }) : t('player.wallet.code.hidden')}
      </Alert>

      <div className="flex flex-wrap items-stretch gap-6">
        <section
          aria-labelledby="code"
          className="relative flex min-w-0 flex-[1_1_420px] flex-col gap-[18px] overflow-hidden rounded-[24px] bg-[repeating-linear-gradient(-60deg,#d91f26_0_14px,#cf1c23_14px_28px)] px-5 py-6 sm:px-[30px] sm:py-7"
        >
          <Mascot className="absolute -end-6 top-[34px] h-[162px] w-auto opacity-95 max-sm:hidden" />
          <div className="relative flex items-center justify-between gap-3">
            <h2 id="code" className="text-sm font-extrabold uppercase tracking-[1.8px]">
              {t('player.wallet.code.title')}
            </h2>
            <span className="rounded-full bg-ink px-2.5 py-1 text-13 font-extrabold">{t('player.wallet.code.ref', { ref: code.ref })}</span>
          </div>
          <span dir="ltr" className="relative self-start font-display text-76 font-black leading-[0.9] tracking-[4px] tabular-nums sm:text-112">
            {code.code ? `${code.code.slice(0, 3)} ${code.code.slice(3)}` : '••• •••'}
          </span>
          <dl className="relative grid grid-cols-2 gap-x-5 gap-y-3.5 rounded-2xl bg-ink/60 px-5 py-[18px]">
            {details.map((d) => (
              <div key={d.label}>
                <dt className="text-13 font-bold uppercase text-[#f4c7c9]">{d.label}</dt>
                <dd className={`mt-1 ${d.look}`}>{d.value}</dd>
              </div>
            ))}
          </dl>
          <div className="relative flex flex-wrap gap-2.5">
            <button
              type="button"
              disabled={resend.isPending}
              onClick={() => resend.mutate(code.ref, { onSuccess: () => setResent(true) })}
              className={`h-[50px] rounded-xl bg-zinc-100 px-5 font-extrabold text-ground hover:bg-white active:bg-zinc-300 ${press}`}
            >
              {t('player.wallet.code.resend')}
            </button>
            {/* Whether cancelling brings back the day's cashback is still open (brief §07), so the dialog doesn't say. */}
            <Confirm
              title={t('player.wallet.code.cancelTitle')}
              body={t('player.wallet.code.cancelBody', { amount: f.money(amount, { cents: true }) })}
              confirm={t('player.wallet.code.cancel')}
              dismiss={t('player.wallet.code.keep')}
              disabled={cancel.isPending}
              onConfirm={() =>
                cancel.mutate(
                  { ref: code.ref, key: cancelKey },
                  {
                    onSuccess: () => {
                      setCancelled(amount)
                      setResent(false)
                      setCancelKey(crypto.randomUUID())
                    },
                  },
                )
              }
              className={`h-[50px] rounded-xl border border-white/60 px-5 font-extrabold hover:bg-white/10 active:bg-white/10 ${press}`}
            >
              {t('player.wallet.code.cancel')}
            </Confirm>
          </div>
        </section>

        <div className="flex min-w-0 flex-[1_1_360px] flex-col gap-4">
          <Card aria-labelledby="at-counter" className="flex flex-col gap-3.5 p-[22px]">
            <h2 id="at-counter" className={eyebrow}>
              {t('player.wallet.code.atCounter')}
            </h2>
            <ol className="flex flex-col gap-3.5">
              {[
                [t('player.wallet.code.step1', { counter }), '[COUNTER ADDRESS] · [OPENING HOURS]'],
                [t('player.wallet.code.step2'), t('player.wallet.code.step2Note')],
                [t('player.wallet.code.step3', { amount: f.money(amount, { cents: true }) }), t('player.wallet.code.step3Note')],
              ].map(([title, note], i) => (
                <li key={title} className="flex gap-3">
                  <span className="flex size-[30px] shrink-0 items-center justify-center rounded-full bg-brand font-extrabold">{i + 1}</span>
                  <span className="flex flex-col leading-snug">
                    <strong>{title}</strong>
                    <span className="text-zinc-400">{note}</span>
                  </span>
                </li>
              ))}
            </ol>
          </Card>
          {noCashbackDay && (
            <Alert tone="danger" icon="warning" title={t('player.wallet.code.noCashback', { date: f.dayMonth(noCashbackDay) })}>
              {t('player.wallet.code.noCashbackBody')}
            </Alert>
          )}
          <Card className="px-[18px] py-1.5">
            {/* GET /wallet's cash already left the code's amount in hold: the balance adds it back, withdrawable is as given. */}
            <dl className="tabular-nums">
              <div className="flex justify-between border-b border-line py-2.5 text-15">
                <dt className="text-zinc-400">{t('player.shell.balance')}</dt>
                <dd className="font-bold">{f.money(wallet.balance + amount, { cents: true })}</dd>
              </div>
              <div className="flex justify-between border-b border-line py-2.5 text-15">
                <dt className="text-zinc-400">{t('player.wallet.code.onHold')}</dt>
                <dd className="font-bold">{f.money(-amount, { cents: true })}</dd>
              </div>
              <div className="flex justify-between py-2.5 text-15">
                <dt className="text-zinc-400">{t('player.wallet.code.stillWithdrawable')}</dt>
                <dd className="font-extrabold">{f.money(wallet.withdrawable, { cents: true })}</dd>
              </div>
            </dl>
          </Card>
        </div>
      </div>
    </>,
  )
}
