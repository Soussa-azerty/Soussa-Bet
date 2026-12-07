import { Fragment, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { usePlayerGames, usePlayerReturns, useSavePlayerFlags } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, CardHeader } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { Icon } from '@/shared/ui/Icon'
import { Tag } from '@/shared/ui/Tag'
import { input, label } from '@/shared/ui/styles'

const PERIODS = [7, 30, 90] as const

/** One player's games over the period, under their row. */
function PlayerGames({ id, days, columns }: { id: string; days: number; columns: number }) {
  const f = useFormat()
  const games = usePlayerGames(id, days).data?.games ?? []
  return (
    <tr>
      <td colSpan={columns} className="bg-ground">
        <ul className="flex flex-col gap-1.5 py-1 text-sm">
          {games.map((g) => (
            <li key={g.slug} className="flex flex-wrap justify-between gap-x-4">
              <span className="font-bold">{g.title}</span>
              <span className="text-zinc-400">
                {f.count(g.rounds)} · {f.money(fromMillimes(g.stakedMillimes))} → {f.money(fromMillimes(g.wonMillimes))} ·{' '}
                <span className="font-bold text-white">{g.rtpBP === undefined ? '—' : f.percent(g.rtpBP / 100, 2)}</span>
              </span>
            </li>
          ))}
        </ul>
      </td>
    </tr>
  )
}

/**
 * The RTP page's per-player report (spec 2026-11-28 §4): each player's real return over 7, 30 or 90 days, flagged
 * outside the owner's limits once they staked 50 TND; the limits are saved here; a player's row opens their games.
 */
export function RtpPlayers() {
  const { t } = useTranslation()
  const f = useFormat()
  const [days, setDays] = useState<number>(7)
  const [open, setOpen] = useState<string | null>(null)
  const report = usePlayerReturns(days).data
  const save = useSavePlayerFlags()
  // The fields start from the saved limits once they've loaded; typing takes over.
  const [edits, setEdits] = useState<{ below?: string; above?: string }>({})
  const [problem, setProblem] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const shown = (bp: number | null | undefined) => (bp == null ? '' : f.amount(bp / 100, { digits: bp % 100 ? 2 : 0 }))
  const below = edits.below ?? shown(report?.playerMinBP)
  const above = edits.above ?? shown(report?.playerMaxBP)
  const columns = 7

  const submit = (event: FormEvent) => {
    event.preventDefault()
    setSaved(false)
    const bp = (text: string) => (text.trim() === '' ? undefined : Math.round(f.parse(text) * 100))
    const lo = bp(below)
    const hi = bp(above)
    if ((lo !== undefined && !Number.isFinite(lo)) || (hi !== undefined && !Number.isFinite(hi)) || (lo !== undefined && hi !== undefined && lo >= hi)) {
      setProblem(t('owner.rtpPlayers.order'))
      return
    }
    setProblem(null)
    save.mutate(
      { playerMinBP: lo, playerMaxBP: hi },
      {
        onSuccess: () => {
          setEdits({})
          setSaved(true)
        },
      },
    )
  }

  return (
    <Card aria-labelledby="rtp-players-h" className="overflow-hidden">
      <CardHeader id="rtp-players-h" title={t('owner.rtpPlayers.title')}>
        <ChipGroup
          label={t('owner.rtpPlayers.period')}
          value={String(days)}
          onChange={(v) => {
            setDays(Number(v))
            setOpen(null)
          }}
          options={PERIODS.map((n) => ({ value: String(n), label: t('owner.rtpPlayers.days', { n }) }))}
        />
      </CardHeader>
      <p className="px-5 pb-3 text-sm text-zinc-400">{t('owner.rtpPlayers.intro')}</p>
      <form noValidate onSubmit={submit} className="flex flex-wrap items-end gap-3 border-t border-line px-5 py-4">
        <label className={label}>
          {t('owner.rtpPlayers.below')}
          <input inputMode="decimal" value={below} onChange={(e) => setEdits({ ...edits, below: e.target.value })} className={`${input} w-32`} />
        </label>
        <label className={label}>
          {t('owner.rtpPlayers.above')}
          <input inputMode="decimal" value={above} onChange={(e) => setEdits({ ...edits, above: e.target.value })} className={`${input} w-32`} />
        </label>
        <Button type="submit" disabled={save.isPending}>
          {t('owner.rtpPlayers.save')}
        </Button>
        {problem && <p className="w-full text-sm font-semibold text-brand-light">{problem}</p>}
        {save.error && (
          <div className="w-full">
            <Alert tone="danger" title={t(errorKey(save.error))} />
          </div>
        )}
        {saved && <p className="w-full text-sm font-semibold text-green-400">{t('owner.rtpPlayers.saved')}</p>}
      </form>
      <div className="overflow-x-auto border-t border-line">
        <table className="data-table min-w-[640px]">
          <thead>
            <tr>
              <th scope="col">{t('owner.rtpPlayers.player')}</th>
              <th scope="col">{t('owner.rtpPlayers.counter')}</th>
              <th scope="col" className="text-end">
                {t('owner.rtpPlayers.rounds')}
              </th>
              <th scope="col" className="text-end">
                {t('owner.rtpPlayers.staked')}
              </th>
              <th scope="col" className="text-end">
                {t('owner.rtpPlayers.won')}
              </th>
              <th scope="col" className="text-end">
                {t('owner.rtpPlayers.rtp')}
              </th>
              <th scope="col">
                <span className="sr-only">{t('owner.rtpPlayers.flagged')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {report?.players.length === 0 && (
              <tr>
                <td colSpan={columns} className="text-zinc-400">
                  {t('owner.rtpPlayers.none')}
                </td>
              </tr>
            )}
            {report?.players.map((p) => (
              <Fragment key={p.id}>
                <tr>
                  <th scope="row" className="font-normal">
                    <button
                      type="button"
                      aria-expanded={open === p.id}
                      aria-label={t('owner.rtpPlayers.games', { name: p.name })}
                      onClick={() => setOpen(open === p.id ? null : p.id)}
                      className="flex min-h-11 items-center gap-2 text-start"
                    >
                      <Icon name={open === p.id ? 'chevronUp' : 'chevronDown'} size={16} />
                      <span className="flex flex-col">
                        <span className="font-bold">{p.name}</span>
                        <span className="text-13 text-zinc-400">{p.id}</span>
                      </span>
                    </button>
                  </th>
                  <td>{p.counter}</td>
                  <td className="text-end">{f.count(p.rounds)}</td>
                  <td className="text-end">{f.money(fromMillimes(p.stakedMillimes))}</td>
                  <td className="text-end">{f.money(fromMillimes(p.wonMillimes))}</td>
                  <td className="text-end font-bold">{p.rtpBP === undefined ? '—' : f.percent(p.rtpBP / 100, 2)}</td>
                  <td>
                    {p.flagged && (
                      <Tag tone="danger" small>
                        {t('owner.rtpPlayers.flagged')}
                      </Tag>
                    )}
                  </td>
                </tr>
                {open === p.id && <PlayerGames id={p.id} days={days} columns={columns} />}
              </Fragment>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  )
}
