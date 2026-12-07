import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { newActionKey, useCounter, useTopUp } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { ltr } from '@/shared/lib/bidi'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { AmountField } from '@/shared/ui/Fields'
import { Counter, PlayerSummary, ResultRow } from './Counter'
import { refusalText, useSelectedPlayer } from '@/features/office/counter'

const firstName = (name: string) => name.split(' ')[0] ?? name

/** Cash in at the counter: the player's balance goes up by what they hand over (owed money is repaid first). */
export default function CounterTopUpPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { player, choose } = useSelectedPlayer()
  const float = fromMillimes(useCounter().data?.floatMillimes ?? 0)
  const topUp = useTopUp()
  const [text, setText] = useState(f.amount(50, { cents: true }))
  const [error, setError] = useState<ReturnType<typeof amountError>>(null)
  const [done, setDone] = useState<{ ref: string; amount: number; name: string } | null>(null)
  // One key per top-up, kept if the same top-up is retried.
  const [key, setKey] = useState(newActionKey)
  const amount = f.parse(text)
  const shown = Number.isFinite(amount) ? amount : 0
  const type = (value: string) => {
    setText(value)
    setError(null)
    setDone(null)
    setKey(newActionKey())
  }
  if (!player) return <Counter>{null}</Counter>
  const cash = fromMillimes(player.cashMillimes)

  const submit = (event: FormEvent) => {
    event.preventDefault()
    // The counter can't hand out more than its own float.
    const problem = amountError(amount, float)
    setError(problem)
    if (problem) return
    topUp.mutate(
      { key, playerId: player.id, amountMillimes: toMillimes(amount) },
      {
        onSuccess: (r) => {
          setDone({ ref: r.ref, amount, name: player.name })
          setKey(newActionKey())
        },
      },
    )
  }

  return (
    <Counter
      selected={{
        id: player.id,
        choose: (id) => {
          choose(id)
          setDone(null)
        },
      }}
    >
      <PlayerSummary name={player.name} meta={`${player.id} · ${ltr(player.maskedMobile)}`} value={f.amount(cash, { cents: true })} caption={t('admin.counter.balance')} />
      <Card>
        <form noValidate onSubmit={submit} className="flex flex-col gap-3.5 p-[18px]">
          {done && (
            <Alert tone="success" title={t('admin.counter.toppedUp', { amount: f.money(done.amount, { cents: true }), name: done.name })}>
              {t('backOffice.send.recorded', { ref: done.ref })}
            </Alert>
          )}
          {topUp.error && <Alert tone="danger" title={refusalText(t, topUp.error, firstName(player.name), f.time)} />}
          <AmountField label={t('admin.counter.cashReceived')} value={text} onChange={(event) => type(event.target.value)} error={error && t(error)} />
          <QuickPicks
            label={t('owner.addFunds.quickAmounts')}
            value={String(amount)}
            onChange={(value) => type(f.amount(Number(value), { cents: true }))}
            options={[20, 50, 100, 200].map((v) => ({ value: String(v), label: f.money(v) }))}
          />
          <ResultRow label={t('admin.counter.newBalance')} value={f.money(done ? cash : cash + shown, { cents: true })} />
          <Button type="submit" size="xl" disabled={topUp.isPending}>
            {t('admin.counter.topUpSubmit', { amount: f.money(shown, { cents: true }), name: firstName(player.name) })}
          </Button>
        </form>
      </Card>
    </Counter>
  )
}
