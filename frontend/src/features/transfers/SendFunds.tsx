import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import type { Role } from '@/features/auth/api'
import {
  newActionKey,
  useDeclineRequest,
  useFillRequest,
  useLedger,
  useRecipients,
  useSend,
  useSendContext,
  useTakeBack,
  type SendContext,
} from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, ListCard, ListRow } from '@/shared/ui/Card'
import { RadioCard, Segmented } from '@/shared/ui/Choice'
import { AmountField, SearchField } from '@/shared/ui/Fields'
import { eyebrow } from '@/shared/ui/styles'
import { TextField } from '@/shared/ui/TextField'

type Recipient = { id: string; name: string; balance: number; role?: Role }
type Direction = 'send' | 'back'

type SendFundsProps = {
  /** "Your reserve" / "My balance". */
  balanceLabel: string
  stepLabel: string
  /** A recipient's second line, when the page knows one ("5 admins · 612 players"). */
  meta?: (id: string) => string | undefined
  /** How a recipient is named on the button ("SA-01", "0171 · Lafayette"). */
  shortName?: (r: Recipient) => string
  /** Show the note field (the owner writes one). */
  withNote?: boolean
  recentFooter?: ReactNode
}

/**
 * Send money to anyone below — the level directly below is listed, anyone deeper is found by search (GET /office/recipients) — or take it
 * back from the level directly below. Same screen for the owner and super admins (GET /office/send-context).
 */
export function SendFunds({ balanceLabel, stepLabel, meta, shortName = (r) => r.name, withNote, recentFooter }: SendFundsProps) {
  const { t } = useTranslation()
  const f = useFormat()
  const [params] = useSearchParams()
  const queryClient = useQueryClient()
  const context = useSendContext()
  const recentRows = useLedger({ events: ['TX'], limit: 5 })
  const send = useSend()
  const takeBack = useTakeBack()
  const fill = useFillRequest()
  const decline = useDeclineRequest()

  const [direction, setDirection] = useState<Direction>('send')
  const [chosenId, setChosenId] = useState<string | null>(params.get('to'))
  const [text, setText] = useState('')
  const [note, setNote] = useState('')
  const [filling, setFilling] = useState<string | null>(null) // the request being answered with this form
  const [error, setError] = useState<ReturnType<typeof amountError> | ReturnType<typeof errorKey>>(null)
  const [done, setDone] = useState<{ ref: string; amount: number; name: string; direction: Direction } | null>(null)
  // One key per action: kept while the same transfer is retried (a lost connection), new once anything changes.
  const [actionKey, setActionKey] = useState<string | null>(null)
  // The search goes to the API once the typing stops; a result chosen from it stays chosen while the search changes.
  const [search, setSearch] = useState('')
  const [q, setQ] = useState('')
  useEffect(() => {
    const id = setTimeout(() => setQ(search.trim()), 300)
    return () => clearTimeout(id)
  }, [search])
  const found = useRecipients(q)
  const [picked, setPicked] = useState<Recipient | null>(null)

  if (!context.data) return context.error ? <Alert tone="danger" title={t(errorKey(context.error))} /> : null
  const balance = fromMillimes(context.data.balanceMillimes)
  const recipients: Recipient[] = context.data.recipients.map((r) => ({ id: r.id, name: `${r.id} · ${r.name}`, balance: fromMillimes(r.balanceMillimes) }))
  if (recipients.length === 0) return <p className="text-15 text-zinc-400">{t('backOffice.send.none')}</p>
  const direct = recipients.find((r) => r.id === chosenId)
  const recipient = direct ?? (picked?.id === chosenId ? picked : undefined) ?? recipients[0]!
  const isDirect = recipients.some((r) => r.id === recipient.id)
  const results = q.length >= 2 ? (found.data?.recipients ?? []) : []
  // Search results not already listed above, plus the one chosen from an earlier search.
  const deeper: Recipient[] = results
    .filter((r) => !recipients.some((d) => d.id === r.id))
    .map((r) => ({ id: r.id, name: `${r.id} · ${r.name}`, balance: fromMillimes(r.balanceMillimes), role: r.role }))
  if (!isDirect && !deeper.some((r) => r.id === recipient.id)) deeper.unshift(recipient)
  const request = context.data.requests[0]
  const amount = f.parse(text)
  const shown = Number.isFinite(amount) ? amount : 0
  const signed = direction === 'send' ? shown : -shown
  const busy = send.isPending || takeBack.isPending || fill.isPending

  const touch = () => {
    setError(null)
    setDone(null)
    setActionKey(null)
  }

  const fillIn = (r: SendContext['requests'][number]) => {
    setChosenId(r.fromId)
    setDirection('send')
    setText(f.amount(fromMillimes(r.amountMillimes)))
    setNote(r.note)
    touch()
    setFilling(r.ref)
  }

  // The server's answer is the truth: the actor's balance comes back with it, the recipient's moved by the amount.
  const settle = (ref: string, balanceMillimes: number, moved: number) => {
    queryClient.setQueryData<SendContext>(['office', 'send-context'], (old) =>
      old && {
        ...old,
        balanceMillimes,
        recipients: old.recipients.map((r) => (r.id === recipient.id ? { ...r, balanceMillimes: r.balanceMillimes + toMillimes(moved) } : r)),
        requests: filling ? old.requests.filter((q) => q.ref !== filling) : old.requests,
      },
    )
    if (!isDirect) setPicked({ ...recipient, balance: recipient.balance + moved })
    setDone({ ref, amount: Math.abs(moved), name: recipient.name, direction })
    setFilling(null)
    setActionKey(null)
    setText('')
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    // Sending can't overdraw this level; taking back can't take more than the recipient holds.
    const problem = amountError(amount, direction === 'send' ? balance : recipient.balance)
    setError(problem)
    if (problem) return
    const key = actionKey ?? newActionKey()
    setActionKey(key)
    const onError = (e: Error) => setError(errorKey(e))
    const answersRequest = filling && request?.ref === filling && request.fromId === recipient.id && direction === 'send' && toMillimes(amount) === request.amountMillimes
    if (answersRequest) {
      fill.mutate({ ref: filling, key }, { onSuccess: (r) => settle(r.ref, r.balanceMillimes, shown), onError })
    } else if (direction === 'send') {
      send.mutate({ toId: recipient.id, amountMillimes: toMillimes(amount), note, key }, { onSuccess: (r) => settle(r.ref, r.balanceMillimes, shown), onError })
    } else {
      takeBack.mutate({ fromId: recipient.id, amountMillimes: toMillimes(amount), key }, { onSuccess: (r) => settle(r.ref, r.balanceMillimes, -shown), onError })
    }
  }

  const recent = (recentRows.data?.rows ?? []).filter((r) => r.kind === 'transfer' || r.kind === 'take_back')

  return (
    <>
      {request && (
        <section
          aria-label={t('backOffice.send.request')}
          className="flex flex-wrap items-center gap-x-[18px] gap-y-3 rounded-2xl border border-danger-line bg-brand-wash px-[18px] py-4"
        >
          <span className="rounded-md bg-brand px-2.5 py-1 text-xs font-extrabold uppercase tracking-[1.2px] text-white">{t('backOffice.send.request')}</span>
          <span className="flex flex-[1_1_360px] flex-col gap-0.5">
            <span className="text-base font-extrabold">
              {t('backOffice.send.requestTitle', { name: `${request.fromId} · ${request.fromName}`, amount: f.money(fromMillimes(request.amountMillimes)) })}
            </span>
            <span className="text-sm text-red-200">{t('backOffice.send.requestMeta', { note: request.note, time: f.time(request.createdAt) })}</span>
          </span>
          <Button variant="secondary" onClick={() => fillIn(request)} disabled={filling === request.ref}>
            {filling === request.ref ? t('backOffice.send.filledIn') : t('backOffice.send.fillIn')}
          </Button>
          <Button variant="outline" disabled={decline.isPending} onClick={() => decline.mutate(request.ref, { onError: (e) => setError(errorKey(e)) })}>
            {t('backOffice.send.decline')}
          </Button>
        </section>
      )}
      {decline.isSuccess && <Alert tone="success" title={t('backOffice.send.declinedRef', { ref: decline.data.ref })} />}

      <div className="flex flex-wrap items-start gap-5">
        <Card className="min-w-0 flex-[999_1_520px]">
          <form noValidate onSubmit={submit} className="flex flex-col gap-[18px] p-[22px]">
            {done && (
              <Alert
                tone="success"
                title={t(done.direction === 'send' ? 'backOffice.send.sent' : 'backOffice.send.takenBack', { amount: f.money(done.amount), name: done.name })}
              >
                {t('backOffice.send.recorded', { ref: done.ref })}
              </Alert>
            )}
            <Segmented
              className="self-start"
              label={t('backOffice.send.direction')}
              value={direction}
              onChange={(value) => {
                setDirection(value as Direction)
                touch()
              }}
              options={[
                { value: 'send', label: t('backOffice.send.send') },
                { value: 'back', label: t('backOffice.send.takeBack'), disabled: !isDirect },
              ]}
            />
            {!isDirect && <p className="text-sm text-zinc-400">{t('backOffice.send.takeBackDirectOnly')}</p>}

            <fieldset className="flex flex-col gap-2">
              <legend className={`${eyebrow} mb-2.5`}>{stepLabel}</legend>
              {recipients.map((r) => (
                <RadioCard
                  key={r.id}
                  name="recipient"
                  checked={r.id === recipient.id}
                  onChange={() => {
                    setChosenId(r.id)
                    touch()
                  }}
                >
                  <span className="flex flex-1 flex-col">
                    <span className="text-base font-extrabold">{r.name}</span>
                    {meta?.(r.id) && <span className="text-13 text-zinc-400">{meta(r.id)}</span>}
                  </span>
                  <span className="text-15 font-extrabold tabular-nums">{f.money(r.balance)}</span>
                </RadioCard>
              ))}
              <SearchField
                label={t('backOffice.send.search')}
                placeholder={t('backOffice.send.searchHint')}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                className="mt-1"
              />
              {deeper.map((r) => (
                <RadioCard
                  key={r.id}
                  name="recipient"
                  checked={r.id === recipient.id}
                  onChange={() => {
                    setPicked(r)
                    setChosenId(r.id)
                    setDirection('send')
                    touch()
                  }}
                >
                  <span className="flex flex-1 flex-col">
                    <span className="text-base font-extrabold">{r.name}</span>
                    {r.role && <span className="text-13 text-zinc-400">{t(`backOffice.roles.${r.role}`)}</span>}
                  </span>
                  <span className="text-15 font-extrabold tabular-nums">{f.money(r.balance)}</span>
                </RadioCard>
              ))}
              {q.length >= 2 && found.data?.recipients.length === 0 && <p className="text-15 text-zinc-400">{t('backOffice.send.noMatch')}</p>}
            </fieldset>

            <AmountField
              label={t('backOffice.send.stepAmount')}
              value={text}
              onChange={(event) => {
                setText(event.target.value)
                touch()
              }}
              error={error ? t(error) : undefined}
            />
            {withNote && <TextField compact label={t('backOffice.note')} value={note} onChange={(event) => setNote(event.target.value)} />}
            <Button type="submit" size="xl" disabled={busy}>
              {t(direction === 'send' ? 'backOffice.send.submit' : 'backOffice.send.submitBack', { amount: f.money(shown), name: shortName(recipient) })}
            </Button>
          </form>
        </Card>

        <aside className="flex min-w-0 flex-[1_1_320px] flex-col gap-4">
          <section aria-labelledby="after-h" className="flex flex-col gap-3.5 rounded-[18px] bg-zinc-100 p-5 text-ground tabular-nums">
            <h2 id="after-h" className="text-13 font-extrabold uppercase tracking-[1.6px] text-zinc-700">
              {t('backOffice.send.after')}
            </h2>
            <AfterRow label={balanceLabel} before={balance} after={balance - signed} />
            <div className="h-px bg-zinc-300" />
            <AfterRow label={recipient.name} before={recipient.balance} after={recipient.balance + signed} />
          </section>
          <ListCard title={t('backOffice.send.recent')} footer={recentFooter}>
            {recent.map((r) => {
              const other = r.kind === 'take_back' ? r.from : r.to
              return (
                <ListRow
                  key={r.ref}
                  title={other ? `${other.id} · ${other.name}` : r.ref}
                  meta={`${f.dateTime(r.at)} · ${r.ref}`}
                  value={f.amount(fromMillimes(r.amountMillimes ?? 0))}
                />
              )
            })}
          </ListCard>
        </aside>
      </div>
    </>
  )
}

function AfterRow({ label, before, after }: { label: string; before: number; after: number }) {
  const f = useFormat()
  return (
    <div className="flex items-baseline justify-between gap-2.5">
      <span className="text-15">{label}</span>
      <span className="flex flex-col items-end">
        <span className="text-13 text-zinc-600 line-through">{f.amount(before)}</span>
        <span className="font-display text-30 font-black leading-none">{f.money(after)}</span>
      </span>
    </div>
  )
}
