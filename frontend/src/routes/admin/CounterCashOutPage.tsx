import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { newActionKey, useCashOut, useCounter } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { ltr } from '@/shared/lib/bidi'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { AmountField } from '@/shared/ui/Fields'
import { eyebrow } from '@/shared/ui/styles'
import { Counter, PlayerSummary, ResultRow } from './Counter'
import { refusalText, useSelectedPlayer } from '@/features/office/counter'

/** Cash out at the counter, in one step (no SMS code since 2026-11-28). Warns that a withdrawal cancels today's cashback (brief §04). */
export default function CounterCashOutPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { player, choose } = useSelectedPlayer()
  const drawer = useCounter().data?.drawer
  const pay = useCashOut()
  const [text, setText] = useState(f.amount(100, { cents: true }))
  const [error, setError] = useState<ReturnType<typeof amountError>>(null)
  const [done, setDone] = useState<{ ref: string; amount: number; name: string } | null>(null)
  const [refused, setRefused] = useState<string | null>(null)
  // One key per cash-out, kept if the same cash-out is retried; a new one once the player or the amount changes.
  const [key, setKey] = useState(newActionKey)
  const amount = f.parse(text)
  const shown = Number.isFinite(amount) ? amount : 0
  const inDrawer = fromMillimes(drawer?.inDrawerMillimes ?? 0)
  const reset = () => {
    setDone(null)
    setRefused(null)
    setKey(newActionKey())
  }
  const type = (value: string) => {
    setText(value)
    setError(null)
    reset()
  }
  if (!player) return <Counter>{null}</Counter>
  const cash = fromMillimes(player.cashMillimes)
  const first = player.name.split(' ')[0] ?? player.name
  const refusal = (err: unknown) => setRefused(refusalText(t, err, first, f.time))
  // No more than the player has, and no more cash than the drawer holds.
  const check = () => {
    const problem = amountError(amount, Math.min(cash, inDrawer))
    setError(problem)
    return !problem
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!check()) return
    setRefused(null)
    pay.mutate(
      { key, playerId: player.id, amountMillimes: toMillimes(amount) },
      {
        onSuccess: (r) => {
          setDone({ ref: r.ref, amount, name: player.name })
          setKey(newActionKey())
        },
        onError: refusal,
      },
    )
  }

  return (
    <Counter
      selected={{
        id: player.id,
        choose: (id) => {
          choose(id)
          reset()
        },
      }}
      aside={
        <Card aria-labelledby="rules-h" className="flex flex-col gap-2 px-[18px] py-4">
          <h2 id="rules-h" className={eyebrow}>
            {t('admin.counter.rules')}
          </h2>
          <p className="text-15 leading-snug text-zinc-300">{t('admin.counter.rulesText')}</p>
        </Card>
      }
    >
      <PlayerSummary name={player.name} meta={`${player.id} · ${ltr(player.maskedMobile)}`} value={f.amount(cash, { cents: true })} caption={t('admin.counter.withdrawable')} />
      <Card>
        <form noValidate onSubmit={submit} className="flex flex-col gap-3.5 p-[18px]">
          {done && (
            <Alert tone="success" title={t('admin.counter.paidOut', { amount: f.money(done.amount, { cents: true }), name: done.name })}>
              {t('backOffice.send.recorded', { ref: done.ref })}
            </Alert>
          )}
          <AmountField label={t('admin.counter.cashToPay')} value={text} onChange={(event) => type(event.target.value)} error={error && t(error)} />
          <QuickPicks
            columns={3}
            label={t('owner.addFunds.quickAmounts')}
            value={amount === cash ? 'all' : String(amount)}
            onChange={(value) => type(f.amount(value === 'all' ? cash : Number(value), { cents: true }))}
            options={[
              { value: '50', label: f.money(50) },
              { value: '100', label: f.money(100) },
              { value: 'all', label: t('admin.counter.payAll', { amount: f.amount(cash) }) },
            ]}
          />
          {/* Only while a cash-out now would cost the player cashback (the player's cashback status). */}
          {player.cashback?.withdrawalCancels && (
            <Alert tone="danger" icon="warning" title={t('admin.counter.cashbackWarnTitle', { name: first })}>
              {t('admin.counter.cashbackWarnBody', { amount: f.amount(fromMillimes(player.cashback.pendingEstimateMillimes), { cents: true }) })}
            </Alert>
          )}
          {refused && <p role="alert" className="text-sm font-semibold text-brand-light">{refused}</p>}
          <ResultRow label={t('admin.counter.drawerAfter')} value={f.money(done ? inDrawer : inDrawer - shown, { cents: true })} />
          <Button type="submit" size="xl" disabled={pay.isPending}>
            {t('admin.counter.payOut', { amount: f.money(shown, { cents: true }), name: first })}
          </Button>
        </form>
      </Card>
    </Counter>
  )
}
