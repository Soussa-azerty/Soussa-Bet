import { NavLink } from 'react-router'
import { cn } from '@/shared/lib/cn'
import { Icon, type IconName } from '@/shared/ui/Icon'

export type DockItem = { to: string; icon: IconName; label: string; end?: boolean }

/**
 * Phone tab bar fixed to the bottom (below lg), above the iPhone home indicator. The page needs
 * pb-[calc(70px+env(safe-area-inset-bottom))] below lg so nothing hides behind it.
 * A tapped tab lights up while its page is still loading (isPending), so the tap shows at once.
 */
export function Dock({ label, items }: { label: string; items: DockItem[] }) {
  return (
    <nav
      aria-label={label}
      // Safe-area insets are physical (the notch's side), so left/right is deliberate here.
      className="bar-glass fixed inset-x-0 bottom-0 z-20 box-content grid h-[70px] border-t border-surface-2 pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] pr-[env(safe-area-inset-right)] lg:hidden"
      style={{ gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}
    >
      {items.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.end}
          className={({ isActive, isPending }) =>
            cn(
              'flex flex-col items-center justify-center gap-1 px-1 text-center text-11 leading-tight transition-opacity active:opacity-60',
              isActive || isPending ? 'font-extrabold text-white' : 'font-bold text-zinc-400',
            )
          }
        >
          {({ isActive, isPending }) => (
            <>
              <Icon name={item.icon} size={24} className={cn('shrink-0', (isActive || isPending) && 'text-brand-light')} />
              {item.label}
            </>
          )}
        </NavLink>
      ))}
    </nav>
  )
}
