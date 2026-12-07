import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { kindKey, useGames, useJackpot, type Game } from '@/features/casino/api'
import { JackpotCards } from '@/features/casino/JackpotCards'
import { useFavourites } from '@/features/casino/favourites'
import { CashbackCard, GameCard } from '@/features/casino/GameCard'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { posterUrl } from '@/shared/posters'
import { buttonClass } from '@/shared/ui/buttonClass'
import { ChipGroup } from '@/shared/ui/Choice'
import { SearchField } from '@/shared/ui/Fields'
import { Mascot } from '@/shared/ui/Logo'
import { Tag } from '@/shared/ui/Tag'
import { CasinoTabs } from './CasinoTabs'
import { MostPlayed } from './MostPlayed'
import { Posters } from './Posters'

const categoryKeys = ['lobby', 'slots', 'table', 'crash', 'jackpots', 'new', 'favourites'] as const
type Category = (typeof categoryKeys)[number]

const inCategory = (category: Category, game: Game, favourites: Set<string>) => {
  switch (category) {
    case 'lobby':
      return true
    case 'jackpots':
      return game.kind === 'jackpot'
    case 'new':
      return game.badge === 'new'
    case 'favourites':
      return favourites.has(game.slug)
    default:
      return game.kind === category
  }
}

// Dealer silhouette over a table coloured by its category.
const felt: Record<string, string> = { roulette: 'bg-brand', blackjack: 'bg-zinc-700', baccarat: 'bg-brand-deep', gameShows: 'bg-zinc-100' }

/** Casino lobby: jackpot and cashback heroes, categories, popular games, live tables, providers. */
export default function CasinoPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const favourites = useFavourites()
  const { majorMillimes: major = 0, minorMillimes: minor = 0, wins = [] } = useJackpot().data ?? {}
  // Minor and Major still to win together, in whole dinars: the big number never shows more than there is.
  const jackpot = minor + major
  const casinoPoster = posterUrl('casino-jackpot')
  // ?category=crash (Home's Crash tile) opens on that category.
  const [params] = useSearchParams()
  const [category, setCategory] = useState<Category>(() => categoryKeys.find((key) => key === params.get('category')) ?? 'lobby')
  // The phone and desktop search boxes share one query; the search and the provider go to the API.
  const [query, setQuery] = useState('')
  const [provider, setProvider] = useState('')
  // The API is asked once the typing stops; with no search and no provider the grid shares the provider list's request.
  const [q, setQ] = useState('')
  useEffect(() => {
    const id = setTimeout(() => setQ(query.trim()), 300)
    return () => clearTimeout(id)
  }, [query])
  const found = useGames({ q: q || undefined, provider: provider || undefined }).data ?? []
  const providers = [...new Set((useGames().data ?? []).map((game) => game.provider))]
  const games = found.filter((game) => game.kind !== 'live')
  const liveTables = found.filter((game) => game.kind === 'live').slice(0, 4)
  const shown = games.filter((game) => inCategory(category, game, favourites))
  const categories = categoryKeys.map(
    (key) => [key, games.filter((game) => inCategory(key, game, favourites)).length] as const,
  )
  const search = { label: t('player.casino.search'), placeholder: t('player.casino.search'), value: query, onChange: (e: { target: { value: string } }) => setQuery(e.target.value) }

  return (
    <div className="flex w-full flex-col gap-6 px-4 pb-14 pt-4 sm:px-6 md:pt-[22px] 2xl:px-10">
      <CasinoTabs />
      <SearchField {...search} className="h-12 md:hidden" />

      {/* Phones put the categories above the jackpot; desktop moves the jackpot back to the top with md:-order-1. */}
      <div className="flex flex-wrap items-center gap-3">
        <ChipGroup
          scroll
          tone="brand"
          label={t('player.casino.category')}
          value={category}
          onChange={(key) => setCategory(key as Category)}
          className="max-w-full"
          options={categories.map(([key, n]) => ({ value: key, label: `${t(`player.casino.categories.${key}`)} ${n}` }))}
        />
        <div className="ms-auto flex flex-wrap gap-2 max-md:hidden">
          <SearchField {...search} className="h-[46px] w-[320px] max-w-full" />
          <select
            aria-label={t('player.casino.provider')}
            value={provider}
            onChange={(event) => setProvider(event.target.value)}
            className="h-[46px] cursor-pointer rounded-xl border border-zinc-700 bg-surface px-3 text-sm font-bold text-white"
          >
            <option value="">{t('player.casino.allProviders')}</option>
            {providers.map((name) => (
              <option key={name}>{name}</option>
            ))}
          </select>
        </div>
      </div>

      <section aria-label={t('player.casino.featured')} className="flex flex-wrap gap-5 md:-order-1">
        <div className="relative flex min-h-[200px] min-w-0 flex-[999_1_620px] flex-col justify-center gap-3 overflow-hidden rounded-[22px] border border-zinc-800 bg-ground bg-[radial-gradient(#2a2a30_1.4px,transparent_1.4px)] bg-[length:18px_18px] p-5 md:min-h-[372px] md:gap-[18px] md:px-10 md:py-[38px]">
          {casinoPoster ? (
            // The user's casino poster (piece 5) in place of the drawn circle and mascot; mirrored in Arabic so its calm
            // side stays under the text.
            <img src={casinoPoster} alt="" className="absolute inset-0 size-full object-cover object-[75%_50%] md:object-center rtl:-scale-x-100" />
          ) : (
            <>
              <span aria-hidden="true" className="absolute end-[-35%] top-1/2 aspect-square w-[78%] -translate-y-1/2 rounded-full bg-brand md:end-[calc(14%-300px)] md:w-[600px]" />
              <span aria-hidden="true" className="absolute end-[calc(14%-160px)] top-[calc(50%-160px)] size-80 rounded-full border-2 border-dashed border-white/45 max-md:hidden" />
              <Mascot className="absolute end-1 top-1/2 h-[80%] w-auto -translate-y-1/2 md:end-[calc(14%-122px)] md:h-[264px]" />
            </>
          )}
          <span className="relative self-start rounded-md bg-brand px-2.5 py-1.5 text-11 font-extrabold uppercase tracking-[1.6px] md:text-13">
            {t('player.casino.jackpotTag')}
          </span>
          {/* The weekly jackpot: what's left to win, big; "coming soon" while nothing is (no week, or both won). The cards below carry each tier. */}
          <h1 className="relative max-w-[55%] font-display text-44 font-black uppercase leading-[0.86] md:text-88">
            {jackpot ? f.money(fromMillimes(jackpot - (jackpot % 1000))) : t('player.casino.jackpotSoon')}
          </h1>
          <p className="relative max-w-[50%] text-sm text-zinc-200 md:max-w-[46%] md:text-17">
            {jackpot ? (
              <>
                <span className="md:hidden">{t('player.casino.jackpotShort')}</span>
                <span className="max-md:hidden">{t('player.casino.jackpotBody')}</span>
              </>
            ) : (
              t('player.casino.jackpotSoonBody')
            )}
          </p>
          <JackpotCards minor={minor} major={major} wins={wins} className="relative w-full max-w-[460px] md:max-w-[min(460px,55%)]" />
          <Link
            to="/promotions"
            className="relative inline-flex h-[50px] items-center self-start rounded-xl bg-zinc-100 px-6 text-17 font-extrabold text-ground hover:bg-white max-md:hidden"
          >
            {t('player.casino.claimCoins')}
          </Link>
        </div>
        <CashbackCard title={t('player.casino.cashbackTitle')} body={t('player.casino.cashbackBody')} cta={t('player.liveCasino.howItWorks')} to="/promotions" className="max-md:hidden" />
      </section>

      <Posters lead="casino" />
      <MostPlayed />

      <section aria-labelledby="popular" className="flex flex-col gap-4">
        <div className="flex items-baseline justify-between">
          <h2 id="popular" className="font-display text-32 font-black uppercase leading-none md:text-40">
            {t('player.casino.popular')}
          </h2>
          <span className="text-sm text-zinc-400">{t('player.casino.gameCount', { n: shown.length })}</span>
        </div>
        {shown.length ? (
          <div className="grid grid-cols-3 gap-x-2.5 gap-y-4 sm:grid-cols-[repeat(auto-fill,minmax(172px,1fr))] sm:gap-x-4 sm:gap-y-[22px]">
            {shown.map((game) => (
              <GameCard key={game.slug} game={game} />
            ))}
          </div>
        ) : (
          <p className="rounded-[18px] border border-dashed border-zinc-700 px-5 py-10 text-center text-15 text-zinc-400">{t('player.casino.noGames')}</p>
        )}
      </section>

      <CashbackCard title={t('player.casino.cashbackTitle')} body={t('player.casino.cashbackBody')} cta={t('player.liveCasino.howItWorks')} to="/promotions" className="md:hidden" />

      <section aria-labelledby="live-tables" className="flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3">
          <h2 id="live-tables" className="flex items-center gap-3 font-display text-32 font-black uppercase leading-none md:text-40">
            <span aria-hidden="true" className="size-3 rounded-full bg-brand" />
            {t('common.nav.liveCasino')}
          </h2>
          <Link to="/live-casino" className="text-15 font-bold hover:text-brand-light">
            {t('player.casino.allLiveTables')}
          </Link>
        </div>
        <div className="grid grid-cols-[repeat(auto-fill,minmax(min(280px,100%),1fr))] gap-4">
          {liveTables.map((table) => (
            <article key={table.slug} className="overflow-hidden rounded-2xl border border-zinc-800 bg-surface">
              <div aria-hidden="true" className="relative h-[190px] overflow-hidden bg-[#2c2c32]">
                <Tag tone="brand" small className="absolute start-3 top-3">
                  {t('player.bet.live')}
                </Tag>
                <span className="absolute start-[calc(50%-22px)] top-[26px] size-11 rounded-full bg-surface-2" />
                <span className="absolute start-[calc(50%-40px)] top-[76px] h-[60px] w-20 rounded-t-[40px] bg-surface-2" />
                <span className={`absolute -bottom-[60px] start-[6%] h-[150px] w-[88%] rounded-[50%] border-4 border-ground ${felt[table.category ?? ''] ?? 'bg-brand'}`} />
              </div>
              <div className="flex items-center gap-3 px-4 py-3.5">
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="font-bold">{table.title}</span>
                  <span className="text-13 text-zinc-400">
                    {t(`player.casino.kinds.${kindKey(table)}`, { provider: table.provider })}
                    {table.minMillimes != null && table.maxMillimes != null && (
                      <span className="tabular-nums">
                        {' '}
                        · {f.amount(fromMillimes(table.minMillimes), { cents: table.minMillimes < 1000 })} – {f.money(fromMillimes(table.maxMillimes))}
                      </span>
                    )}
                  </span>
                </span>
                <Link to={`/games/${table.slug}`} aria-label={t('player.liveCasino.play', { table: table.title })} className={buttonClass({ variant: 'secondary' })}>
                  {t('player.casino.join')}
                </Link>
              </div>
            </article>
          ))}
        </div>
      </section>

      <section aria-labelledby="providers" className="flex flex-col gap-4">
        <h2 id="providers" className="font-display text-32 font-black uppercase leading-none md:text-40">
          {t('player.casino.providers')}
        </h2>
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          {Array.from({ length: 6 }, (_, i) => (
            <li key={i} className="flex h-[72px] items-center justify-center rounded-[14px] border border-zinc-800 bg-surface text-15 font-bold text-zinc-300">
              [Provider logo]
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}
