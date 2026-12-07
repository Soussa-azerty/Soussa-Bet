import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSession } from '@/features/auth/session'
import { useGames } from '@/features/casino/api'
import { CashbackCard, LivePill, TableArtwork, type TableArt } from '@/features/casino/GameCard'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { ChipGroup } from '@/shared/ui/Choice'
import { SearchField } from '@/shared/ui/Fields'
import { Mascot } from '@/shared/ui/Logo'
import { StatusDot } from '@/shared/ui/Tag'
import { CasinoTabs } from './CasinoTabs'

const categoryKeys = ['all', 'roulette', 'blackjack', 'baccarat', 'gameShows', 'poker'] as const
type Category = (typeof categoryKeys)[number]
const artOf: Record<string, TableArt> = { roulette: 'roulette', blackjack: 'cards', baccarat: 'stripes', gameShows: 'wheel', poker: 'dots' }

const cta = 'relative inline-flex h-[50px] items-center self-start rounded-xl bg-zinc-100 px-6 text-17 font-extrabold text-ground hover:bg-white'

/** Live casino lobby: hero, table categories, live tables with their limits. */
export default function LiveCasinoPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [category, setCategory] = useState<Category>('all')
  const [query, setQuery] = useState('')
  const { data: session } = useSession()
  const tables = useGames({ kind: 'live' }).data ?? []
  const shown = tables.filter((table) => (category === 'all' || table.category === category) && table.title.toLowerCase().includes(query.trim().toLowerCase()))
  const categories = categoryKeys.map((key) => [key, tables.filter((table) => key === 'all' || table.category === key).length] as const)
  // The lowest table minimum, for "bets from".
  const lowest = Math.min(...tables.map((table) => table.minMillimes ?? Infinity))
  const from = Number.isFinite(lowest) ? f.money(fromMillimes(lowest), { cents: true }) : '[MIN]'

  return (
    <div className="flex w-full flex-col gap-6 px-4 pb-14 pt-4 sm:px-6 md:pt-[22px] 2xl:px-10">
      <CasinoTabs />
      {/* Neither design shows this title: desktop has the hero, phones the casino / live casino switch. */}
      <h1 className="sr-only">{t('common.nav.liveCasino')}</h1>
      <p className="flex flex-wrap items-center justify-between gap-2 text-sm md:hidden">
        <span className="inline-flex items-center gap-2 font-bold">
          <StatusDot tone="live" />
          {t('player.liveCasino.tablesLive', { n: tables.length })}
        </span>
        <span className="text-zinc-400">{t('player.liveCasino.betsFrom', { amount: from })}</span>
      </p>

      <section aria-label={t('player.casino.featured')} className="flex flex-wrap gap-5 max-md:hidden">
        <div className="relative flex min-h-[360px] min-w-0 flex-[999_1_620px] flex-col justify-center gap-5 overflow-hidden rounded-[22px] border border-zinc-800 bg-ground bg-[radial-gradient(#2a2a30_1.4px,transparent_1.4px)] bg-[length:18px_18px] px-10 py-10">
          {/* A red glow behind the wheel, which turns slowly unless the device asks for less motion. */}
          <span aria-hidden="true" className="absolute -end-40 -top-40 size-[680px] rounded-full bg-brand/35 blur-3xl" />
          <span
            aria-hidden="true"
            className="absolute -end-[120px] -top-[95px] size-[520px] rounded-full border-[6px] border-zinc-100 bg-[repeating-conic-gradient(#d91f26_0_9.73deg,#050506_9.73deg_19.46deg)] shadow-[0_0_80px_rgba(217,31,38,0.45)] motion-safe:animate-[spin_40s_linear_infinite]"
          />
          <span aria-hidden="true" className="absolute end-[26px] top-[51px] size-[229px] rounded-full border-[3px] border-zinc-100 bg-line" />
          <Mascot className="absolute -bottom-3.5 end-[60px] h-[251px] w-auto drop-shadow-[0_10px_24px_rgba(0,0,0,0.6)]" />
          <span className="relative self-start">
            <LivePill>{t('player.liveCasino.tablesLiveNow', { n: tables.length })}</LivePill>
          </span>
          <h2 className="relative max-w-[55%] font-display text-84 font-black uppercase leading-[0.86] drop-shadow-[0_2px_0_rgba(0,0,0,0.6)]">
            {t('player.liveCasino.heroTitle')}
          </h2>
          <p className="relative max-w-[min(46%,52ch)] text-17 text-zinc-200">{t('player.liveCasino.heroBody', { amount: from })}</p>
          <div className="relative flex flex-wrap gap-3">
            {/* Nothing until the session is known, so a player never sees "Join to play" flash. */}
            {session !== undefined &&
              (session ? (
                <a href="#live-now" className={cta}>
                  {t('player.liveCasino.playNow')}
                </a>
              ) : (
                <Link to="/signup" className={cta}>
                  {t('player.liveCasino.joinToPlay')}
                </Link>
              ))}
            <a href="#live-now" className="inline-flex h-[50px] items-center rounded-xl border-2 border-zinc-100/70 px-6 text-17 font-extrabold text-white hover:bg-white/10">
              {t('player.casino.allLiveTables')}
            </a>
          </div>
        </div>
        <CashbackCard title={t('player.liveCasino.cashbackTitle')} body={t('player.liveCasino.cashbackBody')} cta={t('player.liveCasino.howItWorks')} to="/promotions" />
      </section>

      <div className="flex flex-wrap items-center gap-3">
        <ChipGroup
          scroll
          tone="brand"
          label={t('player.casino.category')}
          value={category}
          onChange={(key) => setCategory(key as Category)}
          className="max-w-full"
          options={categories.map(([key, n]) => ({ value: key, label: `${t(`player.liveCasino.categories.${key}`)} ${n}` }))}
        />
        <SearchField
          label={t('player.liveCasino.search')}
          placeholder={t('player.liveCasino.search')}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          className="ms-auto h-[46px] w-[320px] max-w-full max-md:hidden"
        />
      </div>

      <section aria-labelledby="live-now" className="flex flex-col gap-4">
        <div className="flex flex-wrap items-baseline justify-between gap-2.5 max-md:sr-only">
          <h2 id="live-now" className="scroll-mt-4 font-display text-32 font-black uppercase leading-none md:text-40 lg:scroll-mt-[140px] min-[1800px]:scroll-mt-[88px]">
            {t('player.sports.liveNow')}
          </h2>
          <span className="inline-flex items-center gap-4 text-sm text-zinc-400 max-md:hidden">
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
        {shown.length === 0 && (
          <p className="rounded-[18px] border border-dashed border-zinc-700 px-5 py-10 text-center text-15 text-zinc-400">{t('player.liveCasino.noTables')}</p>
        )}
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fill,minmax(300px,1fr))] sm:gap-[18px]">
          {shown.map((table) => (
            <article key={table.slug} className="flex min-w-0 flex-col overflow-hidden rounded-[18px] border border-zinc-800 bg-surface">
              <Link to={`/games/${table.slug}`} aria-label={t('player.liveCasino.play', { table: table.title })}>
                <TableArtwork art={artOf[table.category ?? ''] ?? 'dots'} title={table.title} />
              </Link>
              {table.minMillimes != null && table.maxMillimes != null && (
                <p className="px-3 pb-3 pt-2.5 text-13 tabular-nums text-zinc-400 sm:px-3.5 sm:pb-3.5 sm:pt-3 sm:text-sm">
                  {f.amount(fromMillimes(table.minMillimes), { cents: table.minMillimes < 1000 })} – {f.money(fromMillimes(table.maxMillimes))}
                </p>
              )}
            </article>
          ))}
        </div>
      </section>
    </div>
  )
}
