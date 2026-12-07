import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useEvents, type SportEvent } from '@/features/betting/api'
import { BetSlip } from '@/features/betting/BetSlip'
import { knownSport } from '@/features/betting/api'
import { MatchRow } from '@/features/betting/Odds'
import { PhoneBetSlip } from '@/features/betting/PhoneBetSlip'
import { cn } from '@/shared/lib/cn'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { StatusDot, Tag } from '@/shared/ui/Tag'
import { sportKeys, type SportKey } from './data'

type Competition = { id: number; sport: string; name: string; events: SportEvent[] }

/** Everything live, by competition (the first event opened on its other markets), with the match tracker and the bet slip. */
export default function InPlayPage() {
  const { t } = useTranslation()
  // The sidebar (wide screens) and the chips (narrower) pick the same sport.
  const [sport, setSport] = useState<SportKey | 'all'>('all')
  const all = useEvents(true).data?.items ?? []
  const competitions: Competition[] = []
  for (const e of all) {
    const c = competitions.find((x) => x.id === e.competition.id)
    if (c) c.events.push(e)
    else competitions.push({ id: e.competition.id, sport: e.sport, name: [e.competition.category, e.competition.name].filter(Boolean).join(' · '), events: [e] })
  }
  const counts = sportKeys.map((key) => [key, all.filter((e) => e.sport === key).length] as const).filter(([, n]) => n > 0)
  const sports = [['all', all.length] as const, ...counts]
  const shownCompetitions = competitions.filter((c) => sport === 'all' || c.sport === sport)
  const shownMatches = all.filter((e) => sport === 'all' || e.sport === sport)
  const tracked = shownMatches[0]

  return (
    <>
      <div className="grid w-full items-start gap-5 px-4 pb-14 pt-5 lg:grid-cols-[minmax(0,1fr)_340px] lg:px-5 xl:grid-cols-[230px_minmax(0,1fr)_340px] 2xl:px-10">
        <aside className="flex flex-col gap-4 max-xl:hidden">
          <Card className="p-2">
            <h2 className="px-2.5 pb-2 pt-2.5 font-display text-xl font-black uppercase text-zinc-400">{t('player.inPlay.liveSports')}</h2>
            <ul>
              {sports.map(([key, n]) => (
                <li key={key}>
                  <button
                    type="button"
                    aria-pressed={sport === key}
                    onClick={() => setSport(key)}
                    className={cn('relative flex h-12 w-full items-center justify-between rounded-xl pe-3 ps-4 font-bold', sport === key ? 'bg-surface-2' : 'hover:bg-surface-2')}
                  >
                    <span aria-hidden="true" className={cn('absolute start-2 top-3.5 h-5 w-[3px] rounded-sm', sport === key ? 'bg-brand' : 'bg-zinc-700')} />
                    {key === 'all' ? t('player.inPlay.allLive') : t(`player.sportNames.${key}`)}
                    <span className={cn('flex size-6 items-center justify-center rounded-full text-xs font-extrabold', sport === key ? 'bg-brand' : 'bg-zinc-700')}>{n}</span>
                  </button>
                </li>
              ))}
            </ul>
          </Card>
          <Card className="flex flex-col gap-2.5 p-4">
            <span className="text-xs font-extrabold uppercase tracking-[1.5px] text-zinc-400">{t('player.inPlay.dataBy')}</span>
            <span className="self-start rounded-lg border border-zinc-600 px-3 py-1.5 text-sm font-extrabold tracking-[2px]">[Provider]</span>
            <p className="text-13 text-zinc-400">{t('player.inPlay.dataNote')}</p>
          </Card>
        </aside>
  
        <div className="flex min-w-0 flex-col gap-4">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="flex flex-col gap-2">
              <h1 className="flex items-center gap-3 font-display text-46 font-black uppercase leading-[0.9] lg:text-64">
                <span aria-hidden="true" className="size-3 rounded-full bg-brand max-md:hidden lg:size-3.5" />
                {t('common.nav.inPlay')}
              </h1>
              <p className="text-15 text-zinc-400 max-md:hidden">{t('player.inPlay.intro', { n: all.length })}</p>
            </div>
            <span className="inline-flex items-center gap-4 text-sm text-zinc-400 md:hidden">
              <span className="inline-flex items-center gap-2">
                <StatusDot tone="live" />
                {t('player.match.live')}
              </span>
              <span className="inline-flex items-center gap-2">
                <StatusDot tone="on" />
                {t('player.match.finished')}
              </span>
            </span>
          </div>
          <ChipGroup
            scroll
            tone="brand"
            label={t('player.sports.pickSport')}
            value={sport}
            onChange={(key) => setSport(key as SportKey | 'all')}
            className="xl:hidden"
            options={sports.map(([key, n]) => ({ value: key, label: `${key === 'all' ? t('player.sports.all') : t(`player.sportNames.${key}`)} ${n}` }))}
          />
  
          {/* The phone design lists every live match in one card, without competitions or extra markets. */}
          <Card aria-labelledby="live-now" className="overflow-hidden md:hidden">
            <div className="flex items-center justify-between gap-3 bg-surface-2 px-3.5 py-3">
              <h2 id="live-now" className="font-display text-2xl font-black uppercase leading-none">
                {t('player.sports.liveNow')}
              </h2>
              <span className="text-13 text-zinc-400">{t('player.inPlay.events', { n: shownMatches.length })}</span>
            </div>
            <ul>
              {shownMatches.map((e) => (
                <MatchRow key={e.id} event={e} />
              ))}
            </ul>
          </Card>

          <div id="competitions" className="flex flex-col gap-4 max-md:hidden">
            {shownCompetitions.map((c) => {
              const key = knownSport(c.sport)
              return (
                <Card key={c.id} aria-label={c.name} className="overflow-hidden">
                  <div className="flex items-center gap-3 px-3.5 py-3.5 md:px-5">
                    {key && (
                      <Tag tone="outline" small>
                        {t(`player.sportNames.${key}`)}
                      </Tag>
                    )}
                    <h2 className="min-w-0 flex-1 truncate text-lg font-extrabold">{c.name}</h2>
                    <span className="text-13 text-zinc-400">{t('player.inPlay.events', { n: c.events.length })}</span>
                  </div>
                  <ul>
                    {c.events.map((e, ei) => (
                      <MatchRow key={e.id} event={e} defaultOpen={c === shownCompetitions[0] && ei === 0} />
                    ))}
                  </ul>
                </Card>
              )
            })}
            {shownCompetitions.length === 0 && <Card className="px-5 py-6 text-center text-15 text-zinc-400">{t('player.sports.noEvents')}</Card>}
          </div>
        </div>

        {/* shortcut: the feed gives scores only, no match clock or stats (O3): the tracker shows the first live event's score; draw the provider's tracker here once one is chosen. */}
        <aside className="flex min-w-0 flex-col gap-4 max-lg:hidden lg:sticky lg:top-[140px] min-[1800px]:top-[88px]">
          {tracked && (
            <Card aria-labelledby="tracker" className="overflow-hidden">
              <div className="flex items-center justify-between bg-ink px-5 py-4">
                <h2 id="tracker" className="font-display text-26 font-black uppercase leading-none">
                  {t('player.inPlay.tracker')}
                </h2>
                <Tag tone="brand" small>
                  {t('player.bet.live')}
                </Tag>
              </div>
              <div className="flex flex-col gap-3 p-4">
                <span className="text-center text-xs text-zinc-400">{[tracked.competition.category, tracked.competition.name].filter(Boolean).join(' · ')}</span>
                <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2.5">
                  <span className="text-end text-15 font-extrabold">{tracked.home}</span>
                  <span className="font-display text-44 font-black leading-none tabular-nums">
                    {tracked.score ? `${tracked.score.home} – ${tracked.score.away}` : '–'}
                  </span>
                  <span className="text-15 font-extrabold">{tracked.away}</span>
                </div>
              </div>
            </Card>
          )}
          <BetSlip />
        </aside>
      </div>
      <PhoneBetSlip />
    </>
  )
}
