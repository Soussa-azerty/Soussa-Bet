import { useTranslation } from 'react-i18next'
import { NavLink } from 'react-router'
import { cn } from '@/shared/lib/cn'

/** Phone-only switch between the casino and live casino lobbies (desktop has both in the header). */
export function CasinoTabs() {
  const { t } = useTranslation()
  return (
    <nav aria-label={t('common.nav.casino')} className="grid grid-cols-2 gap-1 rounded-[14px] border border-zinc-800 bg-ink p-1 md:hidden">
      {(['/casino', '/live-casino'] as const).map((to) => (
        <NavLink
          key={to}
          to={to}
          className={({ isActive }) =>
            cn('flex h-11 items-center justify-center rounded-[10px] text-base font-bold', isActive ? 'bg-brand text-white' : 'text-zinc-200')
          }
        >
          {t(to === '/casino' ? 'common.nav.casino' : 'common.nav.liveCasino')}
        </NavLink>
      ))}
    </nav>
  )
}
