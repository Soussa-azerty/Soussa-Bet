import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams, useSearchParams } from 'react-router'
import { artFor, kindKey, useDemoBalance, useGame, useGames, useLaunch } from '@/features/casino/api'
import { FavouriteToggle } from '@/features/casino/GameCard'
import { useSession } from '@/features/auth/session'
import { useWallet } from '@/features/player/wallet'
import { useFormat } from '@/i18n/useFormat'
import { NotFoundPage } from '@/routes/NotFoundPage'
import logo from '@/shared/assets/logo.svg'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { Alert } from '@/shared/ui/Alert'
import { Card } from '@/shared/ui/Card'
import { Segmented } from '@/shared/ui/Choice'
import { GameArt } from '@/shared/ui/GameArt'
import { Icon } from '@/shared/ui/Icon'

const languages = ['en', 'fr', 'ar'] as const

function Section({ title, open, children }: { title: string; open?: boolean; children: ReactNode }) {
  return (
    <details open={open} className="group border-t border-line first:border-t-0">
      <summary className="flex min-h-[58px] cursor-pointer list-none items-center justify-between px-[18px] text-lg font-bold [&::-webkit-details-marker]:hidden">
        {title}
        <Icon name="chevronDown" size={18} className="transition-transform group-open:rotate-180" />
      </summary>
      <div className="px-[18px] pb-3">{children}</div>
    </details>
  )
}

/**
 * A casino game: the provider's window, play mode, how to play and similar games. Only Bulldog Bonanza is designed; every game uses its layout.
 * Below lg the page draws its own header (PlayerLayout drops its top bar; the dock stays): window first, then controls, similar games and info.
 */
export default function GamePage() {
  const { t, i18n } = useTranslation()
  const f = useFormat()
  const wallet = useWallet()
  const { slug = '' } = useParams()
  // The mode lives in the URL, so the site's top bar (PlayerLayout) shows the play money too, and a reload stays in demo.
  const [params, setParams] = useSearchParams()
  const mode = params.get('mode') === 'demo' ? 'demo' : 'real'
  const frame = useRef<HTMLDivElement>(null)
  const found = useGame(slug)
  const language = languages.find((l) => l === i18n.language) ?? 'en'
  // Games (real money and demo) only for a signed-in player: asking signed out would answer 401, which resets the session's queries and asks again.
  const session = useSession()
  const signedOut = session.isSuccess && session.data?.role !== 'player'
  const launch = useLaunch(slug, mode, language, found.isSuccess && session.isSuccess && !signedOut)
  // Demo plays on today's play money, kept fresh while the game is open; the launch's answer shows until then.
  const demoBalance = useDemoBalance(mode === 'demo' && launch.isSuccess)
  const playMoney = mode === 'demo' ? (demoBalance.data?.balanceMillimes ?? launch.data?.demoBalanceMillimes) : undefined
  const frameUrl = launch.data?.url
  const refusal = signedOut ? t('player.game.logInToPlay') : launch.error ? t(errorKey(launch.error)) : null
  const catalogue = useGames().data ?? []
  // Money moves inside the game: what the wallet and the game history show is out of date once the player leaves.
  const queryClient = useQueryClient()
  useEffect(() => () => void queryClient.invalidateQueries({ predicate: (q) => ['wallet', 'me'].includes(String(q.queryKey[0])) }), [queryClient])
  const game = found.data
  if (!game) {
    if (found.error instanceof ApiError && found.error.status === 404) return <NotFoundPage />
    return found.error ? (
      <div className="p-4">
        <Alert tone="danger" title={t(errorKey(found.error))} />
      </div>
    ) : null
  }

  const kind = t(`player.casino.kinds.${kindKey(game)}`, { provider: game.provider })
  const live = game.kind === 'live'
  // Slots suggest slots; a live table suggests other live tables.
  const similar = catalogue.filter((g) => g.slug !== game.slug && (live ? g.kind === 'live' : g.kind === 'slots' || g.kind === 'jackpot')).slice(0, 6)
  const rules = live
    ? (['stake', 'play', 'limits'] as const).map((key) => [t(`player.game.tableRules.${key}.label`), t(`player.game.tableRules.${key}.value`)] as const)
    : (['stake', 'spin', 'autoplay'] as const).map((key) => [t(`player.game.rules.${key}.label`), t(`player.game.rules.${key}.value`)] as const)
  // The provider's window fills the screen; Esc or the browser's own control leaves it.
  const fullScreen = () => void frame.current?.requestFullscreen?.().catch(() => {})

  const controls = (className: string) => (
    <div className={cn('flex items-center gap-2.5', className)}>
      <Segmented
        label={t('player.game.mode')}
        value={mode}
        onChange={(value) => setParams(value === 'demo' ? { mode: 'demo' } : {}, { replace: true })}
        className="max-lg:flex-1"
        options={[
          { value: 'real', label: t('player.game.real') },
          { value: 'demo', label: t('player.game.demo') },
        ]}
      />
      <FavouriteToggle game={game} square />
      <button
        type="button"
        aria-label={t('player.game.fullScreen')}
        onClick={fullScreen}
        className="flex size-[50px] shrink-0 items-center justify-center rounded-xl border border-zinc-800 bg-surface hover:bg-surface-2 active:bg-surface-2"
      >
        <Icon name="expand" />
      </button>
    </div>
  )
  const info = (open: boolean, className: string) => (
    <Card className={cn('overflow-hidden', className)}>
      <Section title={t('player.game.howToPlay')} open={open}>
        <dl className="flex flex-col">
          {rules.map(([label, value], i) => (
            <div key={label} className={cn('flex flex-wrap justify-between gap-x-4 gap-y-1.5 py-3', i < rules.length - 1 && 'border-b border-dashed border-zinc-800')}>
              <dt className="text-15 text-zinc-400">{label}</dt>
              <dd className="text-15 font-bold">{value}</dd>
            </div>
          ))}
        </dl>
      </Section>
      <Section title={t('player.game.features')}>
        <p className="pb-2 text-15 text-zinc-400">[Provider game info]</p>
      </Section>
      <Section title={t('player.game.details')}>
        <p className="pb-2 text-15 text-zinc-400">[Provider game info]</p>
      </Section>
    </Card>
  )

  return (
    <>
      <header className="flex h-16 items-center gap-2 border-b border-surface-2 bg-ink pe-3 ps-1.5 lg:hidden">
        <Link to={live ? '/live-casino' : '/casino'} aria-label={t('player.game.back')} className="flex size-11 shrink-0 items-center justify-center rounded-xl hover:bg-surface-2">
          <Icon name="chevronLeft" size={24} />
        </Link>
        <div className="flex min-w-0 flex-1 flex-col">
          <h1 className="truncate font-display text-28 font-black uppercase leading-[0.95]">{game.title}</h1>
          <span className="truncate text-13 text-zinc-400">{kind}</span>
        </div>
        <Link to="/wallet" className="flex h-11 shrink-0 flex-col justify-center rounded-[10px] border border-zinc-700 bg-surface px-3 leading-tight">
          <span className="text-10 font-semibold text-zinc-400">{t(mode === 'demo' ? 'player.game.demoBalance' : 'player.shell.balance')}</span>
          <span className="text-sm font-extrabold tabular-nums">
            {mode === 'real' ? f.amount(wallet.balance, { cents: true }) : playMoney !== undefined && f.amount(fromMillimes(playMoney), { cents: true })}
          </span>
        </Link>
      </header>

      <div className="flex w-full flex-col gap-[18px] px-3 pb-12 pt-3 sm:px-6 lg:pt-6 2xl:px-10">
        <div className="flex flex-wrap items-center gap-3.5 max-lg:hidden">
          <Link
            to={live ? '/live-casino' : '/casino'}
            aria-label={t('player.game.back')}
            className="flex size-[46px] shrink-0 items-center justify-center rounded-xl border border-zinc-800 bg-surface hover:bg-surface-2"
          >
            <Icon name="chevronLeft" size={22} />
          </Link>
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <h1 className="font-display text-50 font-black uppercase leading-[0.9]">{game.title}</h1>
            <span className="text-15 text-zinc-400">{kind}</span>
          </div>
          {controls('flex-wrap')}
        </div>

        <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_340px]">
          <div className="flex min-w-0 flex-col gap-4">
            <div
              ref={frame}
              className="relative flex aspect-[390/410] flex-col items-center justify-center gap-4 overflow-hidden rounded-[22px] border border-zinc-800 bg-[repeating-linear-gradient(-45deg,#0b0b0d_0_22px,#1a0a0c_22px_44px)] p-6 text-center sm:aspect-video"
            >
              <span
                className={cn(
                  'absolute start-4 top-4 rounded-md px-2.5 py-1.5 text-xs font-extrabold uppercase tracking-[1.6px] sm:text-13',
                  // Demo stays above the game (full screen too): the provider runs it as real play. Clicks pass through to the game.
                  mode === 'real' ? 'bg-brand' : 'pointer-events-none z-10 bg-zinc-100 text-ground',
                )}
              >
                {playMoney === undefined ? t(`player.game.${mode}`) : `${t('player.game.demo')} · ${f.money(fromMillimes(playMoney), { cents: true })}`}
              </span>
              <img src={logo} alt="" className="h-[130px] w-auto sm:h-[147px]" />
              {refusal ? (
                <p role="alert" className="relative max-w-[420px] text-base font-bold">
                  {refusal}
                </p>
              ) : (
                <>
                  <div className="flex items-center gap-3">
                    <span aria-hidden="true" className="size-6 animate-spin rounded-full border-[3px] border-zinc-700 border-t-brand motion-reduce:animate-none" />
                    <span className="text-base font-extrabold sm:text-lg">{t('player.game.window')}</span>
                  </div>
                  <p className="max-w-[420px] text-13 text-zinc-400 sm:text-sm">{t('player.game.windowNote')}</p>
                </>
              )}
              {frameUrl && <iframe title={game.title} src={frameUrl} allow="fullscreen; autoplay" className="absolute inset-0 size-full border-0 bg-ground" />}
            </div>

            {controls('lg:hidden')}

            <section aria-labelledby="more-like-phone" className="flex flex-col gap-2.5 lg:hidden">
              <h2 id="more-like-phone" className="font-display text-26 font-black uppercase leading-none">
                {t('player.game.moreLikeThis')}
              </h2>
              <ul className="grid grid-cols-3 gap-2.5">
                {similar.slice(0, 3).map((g) => (
                  <li key={g.slug}>
                    <Link to={`/games/${g.slug}`} aria-label={g.title} className="block">
                      <GameArt
                        art={artFor(g.slug)}
                        title={g.title}
                        className={cn('aspect-[5/4] rounded-[14px]', artFor(g.slug) === 'ring' ? 'text-ground' : 'text-white')}
                        titleClassName="bottom-2 start-2.5 text-20"
                      />
                    </Link>
                  </li>
                ))}
              </ul>
            </section>

            {info(true, 'max-lg:hidden')}
            {info(false, 'lg:hidden')}
            <p className="text-center text-sm text-zinc-400 lg:hidden">
              <span dir="ltr">18+</span> · {t('player.game.affordToLose')}
            </p>
          </div>

          <aside className="flex min-w-0 flex-col gap-4 max-lg:hidden">
            <Card aria-labelledby="more-like" className="flex flex-col gap-3.5 p-[18px]">
              <h2 id="more-like" className="font-display text-28 font-black uppercase leading-none">
                {t('player.game.moreLikeThis')}
              </h2>
              <ul className="flex flex-col gap-3.5">
                {similar.map((g) => (
                  <li key={g.slug}>
                    <Link to={`/games/${g.slug}`} className="flex items-center gap-3 hover:text-brand-light">
                      <GameArt art={artFor(g.slug)} className="size-[60px] shrink-0 rounded-[10px]" />
                      <span className="flex min-w-0 flex-col">
                        <span className="font-bold">{g.title}</span>
                        <span className="text-13 text-zinc-400">{t(`player.casino.kinds.${kindKey(g)}`, { provider: g.provider })}</span>
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
            <section aria-labelledby="play-for-fun" className="flex items-center gap-3.5 rounded-[18px] bg-zinc-100 p-[18px] text-ground">
              <span className="flex size-[52px] shrink-0 items-center justify-center rounded-full border-2 border-ground font-extrabold" dir="ltr">
                18+
              </span>
              <span className="flex flex-col gap-0.5">
                <h2 id="play-for-fun" className="font-bold">
                  {t('player.game.playForFun')}
                </h2>
                <span className="text-sm text-zinc-700">{t('player.game.affordToLose')}</span>
                <Link to="/account/safer-gambling" className="text-sm font-bold text-brand-deep underline">
                  {t('player.sports.saferTools')}
                </Link>
              </span>
            </section>
          </aside>
        </div>
      </div>
    </>
  )
}
