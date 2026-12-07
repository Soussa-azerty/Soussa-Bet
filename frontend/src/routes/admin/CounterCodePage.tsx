import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { newActionKey, useCheckCode, useCounter, usePayCode, type CheckedCode } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, ListCard } from '@/shared/ui/Card'
import { Icon } from '@/shared/ui/Icon'
import { eyebrow } from '@/shared/ui/styles'
import { Counter, PlayerSummary, ResultRow } from './Counter'
import { refusalText } from '@/features/office/counter'

/**
 * Redeem a 6-digit cash-out code from the player's phone, then pay it out. The code is typed here: the counter never sees
 * a waiting code's digits (only the player has them), so the waiting list only says who and how much.
 */
export default function CounterCodePage() {
  const { t } = useTranslation()
  const f = useFormat()
  const codeId = useId()
  const dashboard = useCounter().data
  const check = useCheckCode()
  const pay = usePayCode()
  const [codeText, setCodeText] = useState('')
  const [code, setCode] = useState<CheckedCode | null>(null)
  const [refused, setRefused] = useState<string | null>(null)
  const [done, setDone] = useState<{ ref: string; amount: number; name: string } | null>(null)
  const [key, setKey] = useState(newActionKey)
  const waiting = dashboard?.waitingCodes ?? []
  const inDrawer = fromMillimes(dashboard?.drawer.inDrawerMillimes ?? 0)
  const amount = code ? fromMillimes(code.amountMillimes) : 0
  const first = code ? (code.playerName.split(' ')[0] ?? code.playerName) : ''

  const submitCheck = (event: FormEvent) => {
    event.preventDefault()
    setDone(null)
    setRefused(null)
    check.mutate(codeText, {
      onSuccess: (c) => {
        setCode(c)
        setKey(newActionKey())
      },
      onError: (err) => {
        setCode(null)
        setRefused(refusalText(t, err, '', f.time))
      },
    })
  }
  const submitPay = (event: FormEvent) => {
    event.preventDefault()
    if (!code) return
    pay.mutate(
      { key, ref: code.ref, code: codeText },
      {
        onSuccess: (r) => {
          setDone({ ref: r.ref, amount, name: code.playerName })
          setCode(null)
          setCodeText('')
        },
        onError: (err) => setRefused(refusalText(t, err, first, f.time)),
      },
    )
  }

  const details = code
    ? [
        { label: t('admin.counter.requested'), value: f.dateTime(code.createdAt) },
        { label: t('admin.counter.validUntil'), value: f.dateTime(code.expiresAt) },
        { label: t('admin.counter.reference'), value: code.ref },
        { label: t('admin.counter.cashback'), value: t('admin.counter.cashbackCancelled') },
      ]
    : []

  return (
    <Counter
      aside={
        <ListCard title={t('admin.counter.codesWaiting')}>
          {waiting.map((w) => (
            <li key={w.ref} className={cn('flex items-center justify-between gap-2.5 border-t border-line px-[18px] py-3', w.ref === code?.ref && 'bg-success-tint')}>
              <span className="flex min-w-0 flex-col">
                <span className="text-15 font-bold">{w.playerName}</span>
                <span className="text-xs text-zinc-400">
                  {f.time(w.createdAt)} · {w.ref}
                </span>
              </span>
              <span className="shrink-0 text-15 font-extrabold">{f.amount(fromMillimes(w.amountMillimes), { cents: true })}</span>
            </li>
          ))}
          {waiting.length === 0 && <li className="border-t border-line px-[18px] py-3 text-sm text-zinc-400">{t('admin.counter.noCodes')}</li>}
        </ListCard>
      }
    >
      <Card>
        <form noValidate onSubmit={submitCheck} className="flex flex-col gap-3.5 p-5">
          {done && (
            <Alert tone="success" title={t('admin.counter.paidOut', { amount: f.money(done.amount, { cents: true }), name: done.name })}>
              {t('backOffice.send.recorded', { ref: done.ref })}
            </Alert>
          )}
          <label htmlFor={codeId} className={eyebrow}>
            {t('admin.counter.codeLabel')}
          </label>
          <div className="flex flex-wrap gap-2.5">
            <input
              id={codeId}
              dir="ltr"
              inputMode="numeric"
              autoComplete="off"
              value={codeText}
              onChange={(event) => {
                setCodeText(event.target.value)
                setCode(null)
                setRefused(null)
              }}
              className={cn(
                'h-[76px] min-w-0 flex-[1_1_260px] rounded-[14px] border-2 bg-ground px-5 font-display text-52 font-black tracking-[6px] text-white outline-none',
                code ? 'border-green-500' : refused ? 'border-brand-light' : 'border-zinc-700',
              )}
            />
            <button
              type="submit"
              disabled={check.isPending}
              className="h-[76px] shrink-0 rounded-[14px] border border-zinc-700 px-[22px] text-base font-extrabold hover:bg-surface-2 active:bg-surface-2"
            >
              {t('admin.counter.checkCode')}
            </button>
          </div>
          {code && (
            <span className="inline-flex items-center gap-2 text-15 font-bold text-green-400">
              <Icon name="check" size={18} />
              {t('admin.counter.codeValid')}
            </span>
          )}
          {refused && (
            <span role="alert" className="inline-flex items-center gap-2 text-15 font-bold text-brand-light">
              <Icon name="alert" size={18} />
              {refused}
            </span>
          )}
        </form>
      </Card>

      {code && (
        <>
          <PlayerSummary light name={code.playerName} meta={code.playerId} value={f.money(amount, { cents: true })} caption={t('admin.counter.toPayOut')}>
            <dl className="grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-x-4 gap-y-2.5 text-sm">
              {details.map((d) => (
                <div key={d.label}>
                  <dt className="text-zinc-700">{d.label}</dt>
                  <dd className="mt-0.5 font-bold">{d.value}</dd>
                </div>
              ))}
            </dl>
          </PlayerSummary>

          <Card>
            <form noValidate onSubmit={submitPay} className="flex flex-col gap-3 p-[18px]">
              <ResultRow label={t('admin.counter.drawerAfter')} value={f.money(inDrawer - amount, { cents: true })} />
              <Button type="submit" size="xl" disabled={pay.isPending}>
                {t('admin.counter.payOut', { amount: f.money(amount, { cents: true }), name: first })}
              </Button>
            </form>
          </Card>
        </>
      )}
    </Counter>
  )
}
