import { useTranslation } from 'react-i18next'
import { Link, Navigate, NavLink, Outlet, useLocation } from 'react-router'
import { roleHome, useSession } from '@/features/auth/session'
import { useLiveUpdates } from '@/features/betting/api'
import { useDemoBalance } from '@/features/casino/api'
import { JackpotWin } from '@/features/casino/JackpotWin'
import { BetSlipProvider } from '@/features/betting/BetSlipProvider'
import { useWallet } from '@/features/player/wallet'
import { LanguageSelect } from '@/i18n/LanguageSelect'
import { useFormat } from '@/i18n/useFormat'
import logo from '@/shared/assets/logo.svg'
import { fromMillimes } from '@/shared/api/money'
import { StreamProvider } from '@/shared/api/StreamProvider'
import { BRAND } from '@/shared/config'
import { cn } from '@/shared/lib/cn'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { Logo } from '@/shared/ui/Logo'
import { Dock } from './Dock'

const mainNav = [
  { to: '/sports', label: 'sports', icon: 'ball' },
  { to: '/in-play', label: 'inPlay', icon: 'live', live: true },
  { to: '/casino', label: 'casino', icon: 'dice' },
  { to: '/live-casino', label: 'liveCasino', icon: 'cards' },
  { to: '/virtuals', label: 'virtuals', icon: 'screen' },
  { to: '/promotions', label: 'promotions', icon: 'gift' },
] as const satisfies ReadonlyArray<{ to: string; label: string; icon: IconName; live?: true }>

const tabs = [
  { to: '/', icon: 'home', label: 'player.shell.home' },
  { to: '/sports', icon: 'ball', label: 'common.nav.sports' },
  { to: '/in-play', icon: 'live', label: 'common.nav.inPlay' },
  { to: '/casino', icon: 'dice', label: 'common.nav.casino' },
  { to: '/my-bets', icon: 'receipt', label: 'player.shell.myBets' },
] as const satisfies ReadonlyArray<{ to: string; icon: IconName; label: string }>

// The monthly maximum winnings per player, in TND (spec 2026-12-05 § A; the backend enforces it from piece C).
const maxWinnings = 100_000

const avatar = 'inline-flex shrink-0 items-center justify-center rounded-full bg-zinc-100 text-ground'
const footerLink = 'inline-flex min-h-11 items-center hover:text-white active:text-white'

/** Public betting site. Browsing works signed out; staff accounts are sent to their back office. The live stream and bet slip are shared by every page. */
export function PlayerLayout() {
  return (
    <StreamProvider>
      <BetSlipProvider>
        <PlayerShell />
      </BetSlipProvider>
    </StreamProvider>
  )
}

function PlayerShell() {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useWallet()
  const { pathname, search } = useLocation()
  const { data: session } = useSession()
  useLiveUpdates(session?.role === 'player')
  // GamePage draws its own phone header (back, title, balance) instead of the site's top bar.
  const inGame = pathname.startsWith('/games/')
  // A demo game (GamePage's ?mode=demo) shows today's play money in the balance's place.
  const demo = inGame && new URLSearchParams(search).get('mode') === 'demo'
  const playMoney = useDemoBalance(demo && session?.role === 'player').data?.balanceMillimes
  if (session && session.role !== 'player') return <Navigate to={roleHome[session.role]} replace />

  const inAccount = pathname.startsWith('/account')
  const balance = (
    <span className="flex flex-col leading-tight">
      <span className="text-10 font-semibold text-zinc-400 lg:text-xs">{t(demo ? 'player.game.demoBalance' : 'player.shell.balance')}</span>
      <span className="text-sm font-extrabold tabular-nums text-white lg:text-base">
        {!demo ? f.money(wallet.balance, { cents: true }) : playMoney !== undefined && f.money(fromMillimes(playMoney), { cents: true })}
      </span>
    </span>
  )

  return (
    <div className="flex min-h-dvh flex-col pb-[calc(70px+env(safe-area-inset-bottom))] lg:pb-0">
      {/* Desktop header */}
      {/* Sticky over the page (the Sports and In-play side columns stick below it). */}
      <header className="sticky top-0 z-40 border-b border-surface-2 bg-ink/85 backdrop-blur-md max-lg:hidden">
        {/* The links sit in the screen's centre: one row from 1800px (logo | links | actions), a centred second row below. */}
        <div className="flex flex-wrap items-center gap-x-7 px-7 2xl:px-10 min-[1800px]:grid min-[1800px]:grid-cols-[1fr_auto_1fr]">
          <Link to="/" className="flex min-h-[72px] items-center">
            <Logo />
          </Link>
          <nav
            aria-label={t('player.shell.main')}
            className="order-last flex w-full flex-wrap justify-center gap-x-1 border-t border-surface-2 min-[1800px]:order-none min-[1800px]:w-auto min-[1800px]:border-t-0"
          >
            {mainNav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                // isPending: the clicked section lights up while its code is still loading.
                className={({ isActive, isPending }) =>
                  cn(
                    'group relative flex items-center gap-2 rounded-lg px-4 py-3.5 text-15 uppercase tracking-[0.6px] hover:bg-white/5',
                    // The underline grows from the centre on hover and stays on the page you're on.
                    'after:absolute after:inset-x-4 after:bottom-0 after:h-[3px] after:rounded-full motion-safe:after:transition-transform motion-safe:after:duration-200',
                    isActive || isPending
                      ? 'font-extrabold text-white after:bg-brand'
                      : 'font-bold text-zinc-300 after:scale-x-0 after:bg-zinc-500 hover:text-white hover:after:scale-x-100',
                  )
                }
              >
                {'live' in item ? (
                  <span aria-hidden="true" className="size-2.5 rounded-full bg-brand motion-safe:animate-pulse" />
                ) : (
                  <Icon name={item.icon} size={18} className="text-zinc-400 group-hover:text-white group-aria-[current=page]:text-brand" />
                )}
                {t(`common.nav.${item.label}`)}
              </NavLink>
            ))}
          </nav>
          <div className="ms-auto flex flex-wrap items-center gap-2.5 py-2.5 min-[1800px]:justify-self-end">
            <LanguageSelect />
            {session !== undefined &&
              (session ? (
                <>
                  <Link to="/wallet" className="flex h-[50px] items-center rounded-xl border border-zinc-700 bg-surface px-4 hover:bg-surface-2">
                    {balance}
                  </Link>
                  <Link to="/wallet" className={buttonClass({ size: 'lg' })}>
                    <Icon name="plus" size={18} />
                    {t('player.shell.deposit')}
                  </Link>
                  <NavLink
                    to="/my-bets"
                    aria-label={t('player.shell.myBets')}
                    className="inline-flex size-12 items-center justify-center rounded-xl border border-zinc-700 bg-surface text-white hover:bg-surface-2 aria-[current=page]:border-zinc-100"
                  >
                    <Icon name="receipt" size={22} />
                  </NavLink>
                  <Link
                    to="/account/personal"
                    aria-label={t('player.shell.account')}
                    aria-current={inAccount ? 'page' : undefined}
                    className={cn(avatar, 'size-12', inAccount && 'ring-[3px] ring-brand')}
                  >
                    <Icon name="user" size={22} />
                  </Link>
                </>
              ) : (
                <>
                  <Link to="/login" className={buttonClass({ variant: 'outline' })}>
                    {t('common.logIn')}
                  </Link>
                  <Link to="/signup" className={buttonClass()}>
                    {t('common.joinNow')}
                  </Link>
                </>
              ))}
          </div>
        </div>
      </header>

      {/* Phone top bar */}
      <header className={cn('h-16 items-center gap-2 border-b border-surface-2 bg-ink pe-3 ps-3.5 lg:hidden', inGame ? 'hidden' : 'flex')}>
        <Link to="/" aria-label={t('player.shell.homeLink', { brand: BRAND })} className="flex min-h-11 shrink-0 items-center gap-2.5">
          <img src={logo} alt="" className="h-[41px] w-[38px] object-contain" />
          {session === null && <span className="font-display text-28 font-black leading-none tracking-[1px] text-white max-[379px]:hidden">{BRAND}</span>}
        </Link>
        {session !== undefined &&
          (session ? (
            <>
              <Link to="/wallet" className="ms-auto flex h-11 items-center rounded-[10px] border border-zinc-700 bg-surface px-3">
                {balance}
              </Link>
              <Link to="/wallet" aria-label={t('player.shell.deposit')} className="inline-flex size-11 shrink-0 items-center justify-center rounded-[10px] bg-brand text-white">
                <Icon name="plus" size={20} />
              </Link>
              <Link
                to="/account"
                aria-label={t('player.shell.account')}
                aria-current={inAccount ? 'page' : undefined}
                className={cn(avatar, 'size-11', inAccount && 'ring-[3px] ring-brand')}
              >
                <Icon name="user" size={20} />
              </Link>
            </>
          ) : (
            <span className="ms-auto flex gap-2">
              <Link to="/login" className={buttonClass({ variant: 'outline' })}>
                {t('player.shell.logIn')}
              </Link>
              <Link to="/signup" className={buttonClass()}>
                {t('player.shell.join')}
              </Link>
            </span>
          ))}
      </header>

      <main className="flex flex-1 flex-col">
        <Outlet />
      </main>

      <footer className="border-t border-surface-2 bg-ink">
        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 border-b border-surface-2 px-4 py-5 sm:px-7 2xl:px-10">
          <Link to="/">
            <Logo />
          </Link>
          <p className="text-15 font-bold text-zinc-200">{t('player.shell.maxWinnings', { amount: f.money(maxWinnings) })}</p>
        </div>
        <div className="flex flex-wrap items-center gap-x-6 gap-y-4 px-4 py-6 sm:px-7 2xl:px-10">
          <span className="flex size-[52px] shrink-0 items-center justify-center rounded-full border-2 border-zinc-100 font-extrabold" dir="ltr">18+</span>
          <span className="flex-[1_1_320px] text-sm text-zinc-400">{t('common.licence')}</span>
          {/* Links are 44px tall (touch minimum); no row gap, so the footer keeps its height. */}
          <nav aria-label={t('player.shell.footer')} className="flex flex-wrap gap-x-6 text-15">
            <Link to="/account/safer-gambling" className={footerLink}>
              {t('player.shell.responsibleGaming')}
            </Link>
            <Link to="/terms" className={footerLink}>
              {t('player.shell.terms')}
            </Link>
            <Link to="/privacy" className={footerLink}>
              {t('player.shell.privacy')}
            </Link>
            <Link to="/help" className={footerLink}>
              {t('player.shell.help')}
            </Link>
          </nav>
          {/* The phone bar has no room for it. */}
          <LanguageSelect className="lg:hidden" />
        </div>
      </footer>

      <Dock label={t('player.shell.main')} items={tabs.map((tab) => ({ to: tab.to, icon: tab.icon, label: t(tab.label), end: tab.to === '/' }))} />
      <JackpotWin player={session?.role === 'player'} />
    </div>
  )
}
