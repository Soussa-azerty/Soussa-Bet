import { type ReactNode, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useGamingReport, useRtp, useSaveRtp } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { cn } from '@/shared/lib/cn'
import { Button } from '@/shared/ui/Button'
import { Card, CardHeader } from '@/shared/ui/Card'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile, StatTile } from '@/shared/ui/Stat'
import { input, label } from '@/shared/ui/styles'
import { Alert } from '@/shared/ui/Alert'
import { OtpField } from '@/shared/ui/Fields'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { periodRange } from '@/shared/lib/period'
import type { zGamingReport, zRtp } from '@/shared/api/generated/zod.gen'
import type { z } from 'zod'
import { RtpPlayers } from './RtpPlayers'

const PRESETS = [94, 95, 96, 97.5]

// One game of GET /office/rtp: its choice is one of its certified variants (%); suspended = the aggregator can't change it.
type Game = {
  slug: string
  name: string
  kind: 'slots' | 'crash' | 'table' | 'jackpot' | 'live'
  variants: number[]
  published: number
  target: number
  suspended?: boolean
  override?: boolean
}

/** The page's rows from an RTP answer: the owner's choice, or the variant in force; a read-only game shows the one in force. */
const rowsOf = (r: z.infer<typeof zRtp>): Game[] =>
  (r.games ?? []).map((g) => {
    const chosen = ((g.editable && r.overrides?.[g.slug]) || g.rtpBP) / 100
    return { slug: g.slug, name: g.title, kind: g.kind, variants: g.variants.map((v) => v / 100), published: chosen, target: chosen, suspended: !g.editable, override: g.slug in (r.overrides ?? {}) }
  })

/** The real return in %, from settled stakes and wins; null before anything was staked. */
const returnOf = (p: { stakesMillimes: number; winsMillimes: number }) => (p.stakesMillimes > 0 ? (p.winsMillimes * 100) / p.stakesMillimes : null)

/** The last 30 days of the casino and live casino: the jackpot's prizes are the house's, not a game's return. A rolled-back
 *  stake counts as a stake and a win (docs/MISSING.md, Known shortcuts), nudging the figure up a little. */
function returns(report: z.infer<typeof zGamingReport> | undefined) {
  const games = report?.products.filter((p) => p.product === 'casino' || p.product === 'liveCasino') ?? []
  const sum = (k: 'stakesMillimes' | 'winsMillimes') => games.reduce((n, p) => n + p[k], 0)
  return {
    wagered: fromMillimes(sum('stakesMillimes')),
    realized: returnOf({ stakesMillimes: sum('stakesMillimes'), winsMillimes: sum('winsMillimes') }),
    byGame: new Map(report?.games.map((g) => [g.game, returnOf(g)])),
  }
}

/** The variant nearest to value, inside [lo, hi] when one is; the game's current target when none fits. */
const nearest = (g: Game, value: number, lo = -Infinity, hi = Infinity) =>
  g.variants.filter((v) => v >= lo && v <= hi).reduce<number | null>((best, v) => (best === null || Math.abs(v - value) < Math.abs(best - value) ? v : best), null) ?? g.target

type AuditType = 'changed' | 'override' | 'reverted' | 'floor' | 'ceiling' | 'cooldown' | 'twoStep'
// game null = network-wide. Rows keep numbers, not text, so the log follows the language switch; cooldown rows hold
// minutes and twoStep rows 0 (off) or 1 (on), the others percentages.
type AuditRow = { key: string; when: string; type: AuditType; game: string | null; from: number; to: number; ref: string }

/** The change log from the RTP section's saves: the network target, each game's own choice set, changed or dropped,
 *  the guardrails, the cooldown and 2-step approval. */
function auditOf(r: z.infer<typeof zRtp> | undefined): AuditRow[] {
  const name = (slug: string) => r?.games?.find((g) => g.slug === slug)?.title ?? slug
  return (r?.history ?? []).flatMap((s) => {
    const was = s.before ?? {}
    const now = s.after
    const base = { when: s.at, ref: `v${s.version}` }
    const rows: AuditRow[] = []
    if (was.targetBP !== undefined && now.targetBP !== undefined && was.targetBP !== now.targetBP) {
      rows.push({ ...base, key: `${s.version}`, type: 'changed', game: null, from: was.targetBP / 100, to: now.targetBP / 100 })
    }
    for (const slug of new Set([...Object.keys(was.overrides ?? {}), ...Object.keys(now.overrides ?? {})])) {
      const from = was.overrides?.[slug]
      const to = now.overrides?.[slug]
      if (from === to) continue
      // A game without its own choice followed the network target (the save's own on the section's first save).
      const after = to ?? now.targetBP ?? from
      const before = from ?? was.targetBP ?? now.targetBP ?? after
      if (after === undefined || before === undefined) continue
      rows.push({ ...base, key: `${s.version}-${slug}`, type: to === undefined ? 'reverted' : 'override', game: name(slug), from: before / 100, to: after / 100 })
    }
    const setting = (type: 'floor' | 'ceiling' | 'cooldown', from: number | null | undefined, to: number | null | undefined, unit = 100) => {
      if (from != null && to != null && from !== to) rows.push({ ...base, key: `${s.version}-${type}`, type, game: null, from: from / unit, to: to / unit })
    }
    setting('floor', was.floorBP, now.floorBP)
    setting('ceiling', was.ceilingBP, now.ceilingBP)
    setting('cooldown', was.cooldownMinutes, now.cooldownMinutes, 1)
    // Absent = off (saves from before 2-step was saved have no twoStep).
    if (s.before && Boolean(was.twoStep) !== Boolean(now.twoStep)) {
      rows.push({ ...base, key: `${s.version}-twoStep`, type: 'twoStep', game: null, from: Number(Boolean(was.twoStep)), to: Number(Boolean(now.twoStep)) })
    }
    return rows
  })
}

const smallCaps = 'text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400'

/** Owner-wide return-to-player control: global target, per-game overrides, guardrails and the change log. */
export default function RtpPage() {
  const { t } = useTranslation()
  const f = useFormat()

  const [published, setPublished] = useState(96)
  const [target, setTarget] = useState(96)
  const [games, setGames] = useState<Game[]>([])
  const [floor, setFloor] = useState(92)
  const [ceiling, setCeiling] = useState(98)
  const [floorText, setFloorText] = useState('92.00')
  const [ceilingText, setCeilingText] = useState('98.00')
  const [twoStep, setTwoStep] = useState(false)
  const [code, setCode] = useState('')
  // The code boxes start fresh after each attempt.
  const [codeKey, setCodeKey] = useState(0)
  const [codeError, setCodeError] = useState<'backOffice.codeError' | 'common.errors.codeInvalid'>()
  const rtp = useRtp()
  const audit = auditOf(rtp.data)
  const [last30] = useState(() => periodRange('last30'))
  const report = useGamingReport(last30)
  const { wagered, realized, byGame } = returns(report.data)
  const save = useSaveRtp()
  const [loaded, setLoaded] = useState(false)
  // The saved guardrails, target and per-game choices, and the aggregator's games (GET /office/rtp), once.
  if (rtp.data && !loaded) {
    setLoaded(true)
    const r = rtp.data
    if (r.floorBP != null && r.ceilingBP != null) {
      setFloor(r.floorBP / 100)
      setCeiling(r.ceilingBP / 100)
      setFloorText((r.floorBP / 100).toFixed(2))
      setCeilingText((r.ceilingBP / 100).toFixed(2))
    }
    if (r.targetBP != null) {
      setTarget(r.targetBP / 100)
      setPublished(r.targetBP / 100)
    }
    setTwoStep(Boolean(r.twoStep))
    setGames(rowsOf(r))
  }
  // While 2-step approval is saved on, every save (turning it off too) needs the authenticator code.
  const needsCode = rtp.data?.twoStep === true

  const pct = (n: number) => f.percent(n, 2)
  const pts = (d: number) => (Math.abs(d) < 1e-9 ? '—' : t('owner.rtp.deltaPts', { value: f.amount(d, { digits: 2, signed: true }) }))
  const clamp = (n: number) => Math.min(ceiling, Math.max(floor, n))
  const round2 = (n: number) => Math.round(n * 100) / 100

  const bp = (n: number) => Math.round(n * 100)
  // Compared in basis points, so a fractional floor (80.5) doesn't count as a change.
  const changed = (now: number, saved: number | null | undefined) => (saved != null && now !== saved ? 1 : 0)
  const pending =
    (target !== published ? 1 : 0) +
    games.filter((g) => !g.suspended && g.target !== g.published).length +
    changed(bp(floor), rtp.data?.floorBP) +
    changed(bp(ceiling), rtp.data?.ceilingBP) +
    (rtp.data && twoStep !== Boolean(rtp.data.twoStep) ? 1 : 0)

  const take = wagered * (1 - target / 100)
  const takeDelta = Math.round(take - wagered * (1 - published / 100))

  // Tolerance-band strip scale: guardrail floor −1 … ceiling +1.
  const lo = floor - 1
  const span = ceiling + 1 - lo
  const at = (v: number) => Math.max(0, Math.min(100, ((v - lo) / span) * 100))

  // Slider scale: whole numbers placed by value (the floor can be fractional), thinned to ≤ 7 so wide guardrails don't crowd.
  const tickStep = [1, 2, 5].find((s) => (ceiling - floor) / s <= 6) ?? 5
  const firstTick = Math.ceil(floor / tickStep)
  const ticks = Array.from({ length: Math.floor(ceiling / tickStep) - firstTick + 1 }, (_, i) => (firstTick + i) * tickStep)

  function choose(index: number, value: number) {
    setGames((gs) => gs.map((g, i) => (i === index ? { ...g, target: value, override: true } : g)))
  }

  /** Floor / ceiling commit on blur so typing "9" never snaps the field mid-entry. */
  function commitBound(which: 'floor' | 'ceiling') {
    const raw = which === 'floor' ? floorText : ceilingText
    const parsed = Number(raw)
    const v = raw.trim() === '' || Number.isNaN(parsed) ? (which === 'floor' ? floor : ceiling) : parsed
    const lo = which === 'floor' ? Math.min(Math.max(80, v), ceiling - 1) : floor
    const hi = which === 'ceiling' ? Math.max(Math.min(99, v), floor + 1) : ceiling
    const fit = (n: number) => Math.min(hi, Math.max(lo, n))
    setFloor(lo)
    setCeiling(hi)
    setFloorText(lo.toFixed(2))
    setCeilingText(hi.toFixed(2))
    setTarget((tg) => fit(tg))
    // Choices must stay inside the guardrails too: the nearest certified variant that fits; read-only games stay as they are.
    setGames((gs) => gs.map((g) => (g.suspended || (g.target >= lo && g.target <= hi) ? g : { ...g, target: nearest(g, g.target, lo, hi) })))
  }

  function apply() {
    if (!pending) return
    if (needsCode && !/^\d{6}$/.test(code)) {
      setCodeError('backOffice.codeError')
      return
    }
    setCodeError(undefined)
    save.mutate(
      {
        floorBP: bp(floor),
        ceilingBP: bp(ceiling),
        targetBP: bp(target),
        // The API wants it, but nothing waits for it: a save reaches the games at once, so the page doesn't offer it.
        cooldownMinutes: rtp.data?.cooldownMinutes ?? 10,
        // Every choice the owner made, saved or new; a read-only game keeps the aggregator's own RTP.
        // The owner's own choices; every other game follows the network target (the API pushes its nearest variant).
        overrides: Object.fromEntries(games.filter((g) => !g.suspended && g.override).map((g) => [g.slug, bp(g.target)])),
        twoStep,
        ...(needsCode && { totpCode: code }),
      },
      {
        onSettled: () => {
          setCode('')
          setCodeKey((k) => k + 1)
        },
        onError: (e) => {
          if (isWrongCode(e)) setCodeError('common.errors.codeInvalid')
        },
        onSuccess: (saved) => {
          setPublished(target)
          // As the save answered: a choice the aggregator couldn't apply has turned its game read-only.
          setGames(rowsOf(saved))
        },
      },
    )
  }

  function revert() {
    setTarget(published)
    setGames((gs) => gs.map((g) => ({ ...g, target: g.published })))
    const r = rtp.data
    if (!r) return
    if (r.floorBP != null && r.ceilingBP != null) {
      setFloor(r.floorBP / 100)
      setCeiling(r.ceilingBP / 100)
      setFloorText((r.floorBP / 100).toFixed(2))
      setCeilingText((r.ceilingBP / 100).toFixed(2))
    }
    setTwoStep(Boolean(r.twoStep))
  }

  function statusOf(g: Game): 'pending' | 'suspended' | 'override' | 'offband' | 'live' {
    if (g.suspended) return 'suspended'
    if (g.target !== g.published) return 'pending'
    if (g.override) return 'override'
    const real = byGame.get(g.slug) ?? null
    if (real !== null && Math.abs(real - g.target) > 1) return 'offband'
    return 'live'
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.rtp')}>
        <BalanceTile label={t('owner.rtp.publishedLabel')} value={pct(published)} />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(210px,1fr))] gap-3.5">
          <StatTile tone="red" label={t('owner.rtp.statTarget')} value={pct(target)} caption={t('owner.rtp.statTargetCaption', { edge: pct(100 - target) })} />
          <StatTile label={t('owner.rtp.statRealized')} value={realized === null ? '—' : pct(realized)} caption={t('owner.rtp.statRealizedCaption')} />
          <StatTile label={t('owner.rtp.statWagered')} value={f.amount(wagered)} caption={t('owner.rtp.statWageredCaption')} />
          <StatTile tone="light" label={t('owner.rtp.statGames')} value={f.count(games.length)} caption={t('owner.rtp.statGamesCaption')} />
        </div>

        <div className="flex flex-wrap items-start gap-5">
          <div className="flex min-w-0 flex-[999_1_560px] flex-col gap-5">
            {/* ---- global target ---- */}
            <Card aria-labelledby="rtp-h" className="flex flex-col gap-5 p-[22px]">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <h2 id="rtp-h" className="text-lg font-extrabold">
                  {t('owner.rtp.controlTitle')}
                </h2>
                <span className="text-sm text-zinc-400">{t('owner.rtp.controlNote')}</span>
              </div>

              <div className="flex flex-wrap items-center gap-x-8 gap-y-4">
                <div className="min-w-0 flex-1 basis-[320px]">
                  <input
                    type="range"
                    min={floor}
                    max={ceiling}
                    step={0.05}
                    value={target}
                    onChange={(e) => setTarget(Number(e.target.value))}
                    aria-label={t('owner.rtp.targetLabel')}
                    className="h-11 w-full accent-brand"
                  />
                  {/* mx-2 = half the native thumb, so 0%/100% line up with the thumb's centre at each end */}
                  <div aria-hidden="true" className="relative mx-2 h-4 text-xs text-zinc-400 tabular-nums">
                    {ticks.map((v) => (
                      <span key={v} className="absolute -translate-x-1/2 rtl:translate-x-1/2" style={{ insetInlineStart: `${((v - floor) / (ceiling - floor)) * 100}%` }}>
                        {f.amount(v, { digits: 2 })}
                      </span>
                    ))}
                  </div>
                  <div className="mt-3.5 flex flex-wrap gap-2.5">
                    {PRESETS.map((v) => (
                      <Button key={v} variant={Math.abs(target - v) < 1e-9 ? undefined : 'outline'} aria-pressed={Math.abs(target - v) < 1e-9} onClick={() => setTarget(clamp(v))}>
                        {pct(v)}
                      </Button>
                    ))}
                  </div>
                </div>
                <div className="text-end">
                  <span className="font-display text-[64px] font-black leading-none tabular-nums">{pct(target)}</span>
                  <span className="mt-1 block text-sm text-zinc-400">
                    {t('owner.rtp.houseEdge', { value: pct(100 - target) })}
                  </span>
                </div>
              </div>

              <div>
                <div aria-hidden="true" className="relative h-2.5 rounded-full bg-zinc-800">
                  {/* inline-start, not left: the range input above runs right-to-left in Arabic */}
                  <span className="absolute top-0 h-2.5 rounded-full bg-zinc-600/60" style={{ insetInlineStart: `${at(target - 1)}%`, width: `${at(target + 1) - at(target - 1)}%` }} />
                  <span className="absolute -top-[5px] h-[20px] w-1 rounded-sm bg-brand-light" style={{ insetInlineStart: `calc(${at(target)}% - 2px)` }} />
                  {realized !== null && <span className="absolute -top-[5px] h-[20px] w-1 rounded-sm bg-zinc-100" style={{ insetInlineStart: `calc(${at(realized)}% - 2px)` }} />}
                </div>
                <div className="mt-2.5 flex flex-wrap gap-x-5 gap-y-1 text-xs text-zinc-400 tabular-nums">
                  <span>
                    <i className="me-1.5 inline-block size-2 rounded-full bg-brand-light" />
                    {t('owner.rtp.bandTarget', { value: pct(target) })}
                  </span>
                  <span>
                    <i className="me-1.5 inline-block size-2 rounded-full bg-zinc-100" />
                    {t('owner.rtp.bandRealized', { value: realized === null ? '—' : pct(realized) })}
                  </span>
                  <span>
                    <i className="me-1.5 inline-block size-2 rounded-full bg-zinc-600" />
                    {t('owner.rtp.bandZone')}
                  </span>
                </div>
              </div>

              <p className="text-13 text-zinc-400">
                {t('owner.rtp.controlFoot', { floor: pct(floor), ceiling: pct(ceiling) })}
              </p>
            </Card>

            {/* ---- per-game overrides ---- */}
            <Card aria-labelledby="rtp-games-h" className="overflow-hidden">
              <CardHeader id="rtp-games-h" title={t('owner.rtp.gamesTitle')}>
                <Button variant="outline" size="sm" onClick={() => setGames((gs) => gs.map((g) => (g.suspended ? g : { ...g, target: nearest(g, published, floor, ceiling), override: false })))}>
                  {t('owner.rtp.resetAll')}
                </Button>
              </CardHeader>
              <div className="overflow-x-auto">
                <table className="data-table min-w-[760px]">
                  <thead>
                    <tr>
                      <th scope="col">{t('owner.rtp.cols.game')}</th>
                      <th scope="col">{t('owner.rtp.cols.target')}</th>
                      <th scope="col">{t('owner.rtp.cols.delta')}</th>
                      <th scope="col">{t('owner.rtp.cols.realized')}</th>
                      <th scope="col" className="text-end">
                        {t('owner.rtp.cols.status')}
                      </th>
                    </tr>
                  </thead>
                  <tbody className="tabular-nums">
                    {games.map((g, i) => {
                      const status = statusOf(g)
                      const d = g.target - target
                      const realizedGame = byGame.get(g.slug) ?? null
                      const off = realizedGame !== null && Math.abs(realizedGame - g.target) > 1
                      return (
                        <tr key={g.slug}>
                          <td>
                            <span className="flex flex-col">
                              <span className="text-15 font-bold">{g.name}</span>
                              <span className="text-13 text-zinc-400">{t(`account.gameHistory.kinds.${g.kind}`)}</span>
                            </span>
                          </td>
                          <td>
                            <span className="flex items-center gap-2">
                              {g.suspended && <Icon name="lock" size={14} className="text-zinc-400" />}
                              <select
                                aria-label={t('owner.rtp.choice', { game: g.name })}
                                value={Math.round(g.target * 100)}
                                disabled={g.suspended}
                                onChange={(event) => choose(i, Number(event.target.value) / 100)}
                                className={cn(input, 'h-11 w-auto min-w-[110px] cursor-pointer font-extrabold disabled:cursor-not-allowed disabled:opacity-60')}
                              >
                                {g.variants.map((v) => (
                                  <option key={v} value={Math.round(v * 100)}>
                                    {pct(v)}
                                  </option>
                                ))}
                              </select>
                            </span>
                          </td>
                          <td className="text-zinc-400">
                            {g.suspended ? '—' : pts(d)}
                          </td>
                          <td>
                            {realizedGame === null ? (
                              <span className="flex flex-col text-zinc-400">
                                <span>—</span>
                                {g.suspended && <span className="text-13">{t('owner.rtp.frozen')}</span>}
                              </span>
                            ) : (
                              <span className="flex flex-col">
                                <span className="text-15 font-extrabold">{pct(realizedGame)}</span>
                                <span className={cn('text-13', off ? 'text-brand-light' : 'text-zinc-400')}>{off ? t('owner.rtp.offBand') : t('owner.rtp.inBand')}</span>
                              </span>
                            )}
                          </td>
                          <td className="text-end">
                            <Badge look={status}>{t(`owner.rtp.status.${status}`)}</Badge>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </Card>
          </div>

          {/* ---- rail ---- */}
          <aside className="flex min-w-0 flex-[1_1_320px] flex-col gap-4">
            <Card aria-labelledby="rtp-impact-h" className="flex flex-col gap-3.5 p-5">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <h2 id="rtp-impact-h" className="text-17 font-extrabold">
                  {t('owner.rtp.impactTitle')}
                </h2>
                <span className="text-13 text-zinc-400 tabular-nums">{t('owner.rtp.impactAt', { value: pct(target) })}</span>
              </div>
              <div className="grid grid-cols-2 gap-3 tabular-nums">
                <ImpactTile label={t('owner.rtp.impactReturn')} value={f.amount(Math.round(wagered * (target / 100)))} sub={t('owner.rtp.tnd30d')} />
                <ImpactTile label={t('owner.rtp.impactTake')} value={f.amount(Math.round(take))} sub={t('owner.rtp.tnd30d')} />
                <ImpactTile label={t('owner.rtp.impactDaily')} value={f.amount(Math.round(take / 30))} sub={t('owner.rtp.tndDaily')} />
                <ImpactTile label={t('owner.rtp.impactDelta')} value={f.amount(takeDelta, { signed: true })} sub={t('owner.rtp.tndTake')} tone={takeDelta !== 0} />
              </div>
            </Card>

            <div className="flex flex-col gap-2.5">
              {save.error && !isWrongCode(save.error) && <Alert tone="danger" title={t(errorKey(save.error))} />}
              {needsCode && pending > 0 && (
                <>
                  <OtpField key={codeKey} legend={t('owner.addFunds.code')} onChange={setCode} />
                  {codeError && <p className="text-sm font-semibold text-brand-light">{t(codeError)}</p>}
                </>
              )}
              <Button size="xl" disabled={pending === 0 || save.isPending} onClick={apply}>
                {pending === 0 ? t('owner.rtp.noPending') : t('owner.rtp.apply', { count: pending })}
              </Button>
              <p className="text-13 text-zinc-400">
                {t('owner.rtp.applyBody', { twoStep: t(twoStep ? 'owner.rtp.on' : 'owner.rtp.off') })}
              </p>
              <Button variant="outline" size="lg" disabled={pending === 0} onClick={revert}>
                {t('owner.rtp.revert')}
              </Button>
            </div>

            <Card aria-labelledby="rtp-guard-h" className="flex flex-col gap-4 p-5">
              <div className="flex flex-col gap-1">
                <h2 id="rtp-guard-h" className="text-17 font-extrabold">
                  {t('owner.rtp.guardTitle')}
                </h2>
                <p className="text-13 text-zinc-400">{t('owner.rtp.guardBody')}</p>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <label className={label}>
                  {t('owner.rtp.floor')}
                  <input
                    type="number"
                    step={0.5}
                    value={floorText}
                    onChange={(e) => setFloorText(e.target.value)}
                    onBlur={() => commitBound('floor')}
                    className={cn(input, 'tabular-nums')}
                  />
                </label>
                <label className={label}>
                  {t('owner.rtp.ceiling')}
                  <input
                    type="number"
                    step={0.5}
                    value={ceilingText}
                    onChange={(e) => setCeilingText(e.target.value)}
                    onBlur={() => commitBound('ceiling')}
                    className={cn(input, 'tabular-nums')}
                  />
                </label>
              </div>
              <fieldset className="flex flex-col gap-2.5">
                <legend className={smallCaps}>{t('owner.rtp.approvals')}</legend>
                <div className="flex flex-wrap gap-2">
                  <Button variant={twoStep ? 'secondary' : 'outline'} size="sm" aria-pressed={twoStep} onClick={() => setTwoStep((v) => !v)}>
                    {t('owner.rtp.twoStep')}
                  </Button>
                </div>
              </fieldset>
            </Card>
          </aside>
        </div>

        {/* ---- change log ---- */}
        <RtpPlayers />
        <Card aria-labelledby="rtp-log-h" className="overflow-hidden">
          <CardHeader id="rtp-log-h" title={t('owner.rtp.logTitle')}>
            <Link to="/owner/ledger" className="text-15 font-bold text-brand-light">
              {t('backOffice.openLedger')}
            </Link>
          </CardHeader>
          <div className="overflow-x-auto">
            <table aria-labelledby="rtp-log-h" className="data-table min-w-[820px]">
              <thead>
                <tr>
                  <th scope="col">{t('backOffice.cols.when')}</th>
                  <th scope="col">{t('backOffice.cols.type')}</th>
                  <th scope="col">{t('owner.rtp.cols.scope')}</th>
                  <th scope="col">{t('owner.rtp.cols.change')}</th>
                  <th scope="col">{t('backOffice.cols.ref')}</th>
                  <th scope="col" className="text-end">
                    {t('owner.rtp.cols.delta')}
                  </th>
                </tr>
              </thead>
              <tbody className="tabular-nums">
                {audit.map((row) => {
                  const percent = row.type !== 'cooldown' && row.type !== 'twoStep'
                  const d = percent ? round2(row.to - row.from) : 0
                  const values = percent ? { from: pct(row.from), to: pct(row.to) } : row.type === 'cooldown' ? { from: row.from, to: row.to } : { to: t(row.to ? 'owner.rtp.on' : 'owner.rtp.off') }
                  return (
                    <tr key={row.key}>
                      <td className="text-zinc-300">{f.dateTime(row.when)}</td>
                      <td>
                        <Badge look={row.type}>{t(`owner.rtp.logType.${row.type}`)}</Badge>
                      </td>
                      <td className="text-15 font-bold">{row.game ?? t('owner.rtp.networkWide')}</td>
                      <td className="text-zinc-300">{t(`owner.rtp.auditText.${row.type}`, values)}</td>
                      <td className="text-zinc-400">{row.ref}</td>
                      <td className={cn('text-end font-extrabold', d === 0 ? 'text-zinc-400' : d > 0 ? 'text-brand-light' : 'text-white')}>{pts(d)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </Card>
      </PageBody>
    </>
  )
}

// Semantic looks straight from the UI kit: LIVE solid red, override white,
// pending / off-band deep-red wash, suspended / reverted outlined dark.
const badgeLook = {
  live: 'bg-brand text-white',
  override: 'bg-zinc-100 text-ground',
  changed: 'bg-zinc-100 text-ground',
  pending: 'bg-brand-wash text-brand-light',
  offband: 'bg-brand-wash text-brand-light',
  suspended: 'border border-zinc-800 bg-ground text-zinc-300',
  reverted: 'border border-zinc-800 bg-ground text-zinc-300',
  floor: 'border border-zinc-800 bg-ground text-zinc-300',
  ceiling: 'border border-zinc-800 bg-ground text-zinc-300',
  cooldown: 'border border-zinc-800 bg-ground text-zinc-300',
  twoStep: 'border border-zinc-800 bg-ground text-zinc-300',
} as const

/** A wrong authenticator code comes back as 403 FORBIDDEN with details.reason TOTP_INVALID. */
const isWrongCode = (error: unknown) => error instanceof ApiError && (error.details as { reason?: string } | undefined)?.reason === 'TOTP_INVALID'

function Badge({ look, children }: { look: keyof typeof badgeLook; children: ReactNode }) {
  return (
    <span className={cn('inline-block whitespace-nowrap rounded-[9px] px-2.5 py-1 text-xs font-extrabold uppercase tracking-[1px]', badgeLook[look])}>
      {children}
    </span>
  )
}

function ImpactTile({ label: lbl, value, sub, tone }: { label: string; value: string; sub: string; tone?: boolean }) {
  return (
    <span className="flex flex-col rounded-xl border border-zinc-800 bg-ground px-3.5 py-3">
      <span className={smallCaps}>{lbl}</span>
      <span className={cn('text-17 font-extrabold', tone && 'text-brand-light')}>{value}</span>
      <span className="text-13 text-zinc-400">{sub}</span>
    </span>
  )
}
