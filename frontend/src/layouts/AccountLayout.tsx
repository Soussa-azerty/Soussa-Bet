import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink, Outlet, useMatch } from 'react-router'
import { useLogout } from '@/features/auth/session'
import { stepsToDo, useMe, useVerification } from '@/features/player/account'
import { cn } from '@/shared/lib/cn'
import { Icon, type IconName } from '@/shared/ui/Icon'

const nav = [
  { to: 'personal', icon: 'user', label: 'personal' },
  { to: 'verification', icon: 'shieldCheck', label: 'verification' },
  { to: 'transfers', icon: 'transfers', label: 'transfers' },
  { to: 'game-history', icon: 'dice', label: 'gameHistory' },
  { to: 'safer-gambling', icon: 'pause', label: 'safer' },
  { to: 'security', icon: 'lock', label: 'security' },
  { to: 'notifications', icon: 'bell', label: 'notifications' },
] as const satisfies ReadonlyArray<{ to: string; icon: IconName; label: string }>

const row = 'relative flex h-12 w-full items-center gap-3 rounded-xl px-3.5 text-base font-bold'

/** Account pages: profile card and section nav on the start side (desktop only; phones reach these pages from /account). */
export function AccountLayout() {
  const { t } = useTranslation()
  const logout = useLogout()
  const onMenu = useMatch('/account')
  const me = useMe().data
  const toDo = stepsToDo(useVerification().data)

  return (
    <div className="flex w-full items-start gap-6 px-4 pb-14 pt-4 sm:px-6 lg:pt-8 2xl:px-10">
      <aside className="flex w-[280px] shrink-0 flex-col gap-3.5 max-lg:hidden">
        <div className="flex items-center gap-3.5 rounded-[18px] border border-zinc-800 bg-surface p-[18px]">
          <span className="flex size-14 shrink-0 items-center justify-center rounded-full bg-brand text-white">
            <Icon name="user" size={26} />
          </span>
          <span className="flex min-w-0 flex-col gap-0.5">
            <span className="text-lg font-bold">{me?.name}</span>
            <span className="text-sm text-zinc-400">{t('account.playerId')}</span>
          </span>
        </div>
        <nav aria-label={t('player.shell.account')} className="flex flex-col gap-0.5 rounded-[18px] border border-zinc-800 bg-surface p-2">
          {nav.map((item) => (
            <NavLink key={item.to} to={item.to} className={({ isActive }) => cn(row, isActive ? 'bg-line text-white' : 'hover:bg-surface-2')}>
              {({ isActive }) => (
                <>
                  {isActive && <span aria-hidden="true" className="absolute start-0 top-3 h-6 w-[3px] rounded-sm bg-brand" />}
                  <Icon name={item.icon} className={isActive ? 'text-brand-light' : 'text-zinc-400'} />
                  {t(`account.nav.${item.label}`)}
                  {item.label === 'verification' && toDo > 0 && (
                    <span className="ms-auto rounded-md bg-brand-tint px-2 py-[3px] text-xs font-extrabold text-brand-light">
                      {t('account.nav.toDo', { n: toDo })}
                    </span>
                  )}
                </>
              )}
            </NavLink>
          ))}
          <span aria-hidden="true" className="mx-2 my-1.5 h-px bg-zinc-800" />
          <button type="button" className={cn(row, 'hover:bg-surface-2')} disabled={logout.isPending} onClick={() => logout.mutate()}>
            <Icon name="logOut" className="text-zinc-400" />
            {logout.isPending ? t('common.loggingOut') : t('common.logOut')}
          </button>
          {logout.isError && (
            <p role="alert" className="px-3.5 pb-2 text-13 font-semibold text-brand-light">
              {t('common.logOutFailed')}
            </p>
          )}
        </nav>
      </aside>
      <div className="flex min-w-0 flex-1 flex-col gap-3.5 lg:gap-[18px]">
        {!onMenu && (
          // 44px tall to tap; the negative margins keep the text where the 20px link sat.
          <Link to="/account" className="-mb-4 -mt-3 inline-flex min-h-11 items-center gap-1 self-start text-sm font-bold text-zinc-300 lg:hidden">
            <Icon name="chevronLeft" size={16} />
            {t('player.shell.account')}
          </Link>
        )}
        <Outlet />
      </div>
    </div>
  )
}

/** Big uppercase title with an optional line under it, at the top of a player page; `children` sit on the end side. */
export function PlayerTitle({ title, intro, children }: { title: ReactNode; intro?: ReactNode; children?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="flex flex-col gap-2">
        <h1 className="font-display text-46 font-black uppercase leading-[0.9] lg:text-64">{title}</h1>
        {intro && <p className="text-15 text-zinc-400 lg:text-17">{intro}</p>}
      </div>
      {children}
    </div>
  )
}
