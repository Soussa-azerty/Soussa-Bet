import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useEvents, useSports, type SportEvent } from '@/features/betting/api'
import { BetSlip } from '@/features/betting/BetSlip'
import { MatchRow } from '@/features/betting/Odds'
import { PhoneBetSlip } from '@/features/betting/PhoneBetSlip'
import { cn } from '@/shared/lib/cn'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { Icon } from '@/shared/ui/Icon'
import { CasinoPicks } from './CasinoPicks'
import { Posters } from './Posters'
import { StayInControl } from './StayInControl'
import { sportKeys, type SportKey } from './data'

/** Sports lobby: live now, starting soon, casino picks and the bet slip. Phones get the same lists, stacked. */
export default function SportsPage() {
  const { t } = useTranslation()
  const sport = (key: SportKey) => t(`player.sportNames.${key}`)
  // The sport picker, A–Z and top leagues narrow both lists; the chips in "Live now" narrow it further.
  const [picked, setPicked] = useState<SportKey | 'all'>('all')
  const [league, setLeague] = useState(0)
  const [liveSport, setLiveSport] = useState<SportKey | 'all'>('all')
  const topLeagues = useSports().data?.topLeagues ?? []
  const live = useEvents(true).data?.items ?? []
  const soon = useEvents(false).data?.items ?? []

  const shown = (e: SportEvent) => (picked === 'all' || e.sport === picked) && (!league || e.competition.id === league)
  const liveHere = live.filter(shown)
  const liveShown = liveHere.filter((e) => liveSport === 'all' || e.sport === liveSport)
  const soonShown = soon.filter(shown)
  const liveCounts = sportKeys.map((key) => [key, liveHere.filter((e) => e.sport === key).length] as const).filter(([, n]) => n > 0)
  const pickSport = (key: SportKey | 'all') => {
    setPicked(key)
    setLiveSport('all')
  }
  const empty = <li className="border-t border-line px-5 py-6 text-center text-15 text-zinc-400">{t('player.sports.noEvents')}</li>

  return (
    <>
      <div className="border-b border-surface-2 px-4 py-3 lg:px-5 2xl:px-10">
        <ChipGroup
          scroll
          label={t('player.sports.pickSport')}
          value={picked}
          onChange={(key) => pickSport(key as SportKey | 'all')}
          options={[{ value: 'all', label: t('player.sports.all') }, ...sportKeys.map((key) => ({ value: key, label: sport(key) }))]}
        />
      </div>
      {/* Home's padding: the banner row bleeds to the screen edge by exactly that much on phones. */}
      <div className="px-4 pt-5 sm:px-6 2xl:px-10">
        <Posters lead="sports" />
      </div>
      <div className="grid w-full items-start gap-5 px-4 pb-10 pt-5 lg:grid-cols-[minmax(0,1fr)_320px] lg:px-5 xl:grid-cols-[220px_minmax(0,1fr)_320px] 2xl:px-10">
        <aside className="flex flex-col gap-4 max-xl:hidden">
          <Card className="p-2">
            <h2 className="px-2.5 pb-2 pt-2.5 font-display text-xl font-black uppercase text-zinc-400">{t('player.sports.topLeagues')}</h2>
            <ul>
              {topLeagues.map((l) => (
                <li key={l.id}>
                  {/* Picking the lit league again shows every league. */}
                  <button
                    type="button"
                    aria-pressed={league === l.id}
                    onClick={() => setLeague(league === l.id ? 0 : l.id)}
                    className={cn('relative flex h-11 w-full items-center justify-between rounded-xl pe-3 ps-4 text-sm font-bold', league === l.id ? 'bg-surface-2' : 'hover:bg-surface-2')}
                  >
                    <span aria-hidden="true" className={cn('absolute start-2 top-3 h-5 w-[3px] rounded-sm', league === l.id ? 'bg-brand' : 'bg-zinc-700')} />
                    {[l.category, l.name].filter(Boolean).join(' ')}
                    <Icon name="chevronRight" size={16} className="text-zinc-500" />
                  </button>
                </li>
              ))}
            </ul>
          </Card>
          <Card className="p-2">
            <h2 className="px-2.5 pb-2 pt-2.5 font-display text-xl font-black uppercase text-zinc-400">{t('player.sports.az')}</h2>
            <ul>
              {[...sportKeys]
                .sort((a, b) => sport(a).localeCompare(sport(b)))
                .map((key) => (
                  <li key={key}>
                    <button
                      type="button"
                      aria-pressed={picked === key}
                      onClick={() => pickSport(key)}
                      className={cn('flex h-11 w-full items-center rounded-xl px-2.5 text-sm font-bold', picked === key ? 'bg-surface-2' : 'hover:bg-surface-2')}
                    >
                      {sport(key)}
                    </button>
                  </li>
                ))}
            </ul>
          </Card>
        </aside>

        <div className="flex min-w-0 flex-col gap-5">
          <h1 className="font-display text-46 font-black uppercase leading-[0.9] lg:sr-only">{t('common.nav.sports')}</h1>

          <Card id="live-now" aria-labelledby="live-now-title" className="scroll-mt-4 overflow-hidden lg:scroll-mt-[140px] min-[1800px]:scroll-mt-[88px]">
            <div className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-4 md:px-5">
              <h2 id="live-now-title" className="flex items-center gap-2.5 font-display text-28 font-black uppercase leading-none">
                <span aria-hidden="true" className="size-2.5 rounded-full bg-brand" />
                {t('player.sports.liveNow')}
              </h2>
              <ChipGroup
                scroll
                label={t('player.sports.filterLive')}
                value={liveSport}
                onChange={(key) => setLiveSport(key as SportKey | 'all')}
                options={[
                  { value: 'all', label: `${t('player.sports.all')} ${liveHere.length}` },
                  ...liveCounts.map(([key, n]) => ({ value: key, label: `${sport(key)} ${n}` })),
                ]}
              />
            </div>
            <ul>{liveShown.length ? liveShown.map((e) => <MatchRow key={e.id} event={e} />) : empty}</ul>
            <Link to="/in-play" className="flex h-14 items-center justify-center gap-1.5 border-t border-line text-sm font-extrabold hover:bg-surface-2">
              {t('player.sports.viewAllLive')}
              <Icon name="chevronRight" size={16} />
            </Link>
          </Card>

          <Card aria-labelledby="soon" className="overflow-hidden">
            <div className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-4 md:px-5">
              <h2 id="soon" className="font-display text-28 font-black uppercase leading-none">
                {t('player.sports.startingSoon')}
              </h2>
              <span className="text-13 text-zinc-400">{t('player.bet.matchResult')}</span>
            </div>
            <ul>{soonShown.length ? soonShown.map((e) => <MatchRow key={e.id} event={e} />) : empty}</ul>
          </Card>

          <CasinoPicks />
        </div>

        <aside className="flex flex-col gap-4 max-lg:hidden lg:sticky lg:top-[140px] min-[1800px]:top-[88px]">
          <BetSlip />
        </aside>
      </div>
      <StayInControl className="mx-4 mb-10 lg:mx-5 2xl:mx-10" />
      <PhoneBetSlip />
    </>
  )
}
