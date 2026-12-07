import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink, Outlet } from 'react-router'
import type { Role } from '@/features/auth/api'
import { LogoutButton } from '@/features/auth/LogoutButton'
import { useSession } from '@/features/auth/session'
import type { en } from '@/i18n/en'
import { LanguageSelect } from '@/i18n/LanguageSelect'
import { cn } from '@/shared/lib/cn'
import { useDrag } from '@/shared/lib/useDrag'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { Logo } from '@/shared/ui/Logo'
import { Dock } from './Dock'

export type NavItem = { to: string; label: keyof typeof en.backOffice.nav; icon: IconName }

const badgeLook: Record<Exclude<Role, 'player'>, string> = {
  owner: 'bg-brand text-white',
  super_admin: 'bg-zinc-100 text-ground',
  admin: 'border border-zinc-100',
}

/**
 * Owner, super admin and admin share this shell; only the badge, the nav and the account card differ.
 * Desktop (lg+) shows the sidebar. Phones get a top bar whose hamburger opens the same sidebar in a <dialog> drawer
 * (focus trap, Esc and backdrop come with showModal), plus a dock with the first four pages.
 */
export function BackOfficeLayout({ nav }: { nav: NavItem[] }) {
  const { t } = useTranslation()
  const { data: session } = useSession()
  const menu = useRef<HTMLDialogElement>(null)
  const [menuOpen, setMenuOpen] = useState(false)

  useEffect(() => {
    const dialog = menu.current
    if (!dialog) return
    if (menuOpen && !dialog.open) dialog.showModal()
    if (!menuOpen && dialog.open) dialog.close()
  }, [menuOpen])

  // A swipe back toward its edge closes the drawer: it follows the finger 1:1, resists a pull the other way, and on
  // release closes if the flick would carry it past half its width (mirrored in Arabic).
  const swipe = useDrag(
    'x',
    (offset) => {
      if (!menu.current) return
      const toEdge = document.documentElement.dir === 'rtl' ? offset : -offset
      menu.current.style.transition = 'none'
      menu.current.style.translate = `${toEdge > 0 ? offset : offset / 4}px 0`
    },
    (landing) => {
      const dialog = menu.current
      if (!dialog) return
      dialog.style.transition = ''
      dialog.style.translate = ''
      if ((document.documentElement.dir === 'rtl' ? landing : -landing) > dialog.offsetWidth / 2) dialog.close()
    },
  )

  // RequireRole above this layout guarantees a staff session.
  if (!session || session.role === 'player') return null
  const { role } = session
  const roleName = t(`backOffice.roles.${role}`)

  const account =
    role === 'owner'
      ? { name: t('backOffice.account.owner'), lines: [t('backOffice.account.twoStepOn')] }
      : role === 'super_admin'
        ? { name: session.name, lines: [t('backOffice.account.reportsToOwner')] }
        : {
            name: session.name,
            lines: [t('backOffice.account.superAdmin', { name: session.parentName }), t('backOffice.account.signedInStaff', { name: '[Staff name]' })],
          }

  const logo = (
    <Logo
      compact
      badge={<span className={cn('rounded-[5px] px-[7px] py-0.5 text-11 font-extrabold uppercase tracking-[1.4px]', badgeLook[role])}>{roleName}</span>}
    />
  )
  // The sidebar's nav and account card, shared by the desktop sidebar and the phone drawer.
  const sidebar = (onNavigate?: () => void) => (
    <>
      <nav aria-label={roleName} className="flex flex-col gap-1">
        {nav.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            onClick={onNavigate}
            // isPending: the tapped page lights up while its code is still loading.
            className={({ isActive, isPending }) =>
              cn(
                'flex min-h-[46px] items-center gap-3 rounded-xl px-3.5 py-1.5 text-base font-bold transition-colors',
                isActive || isPending ? 'bg-surface-2 text-white' : 'text-zinc-300 hover:bg-surface active:bg-surface',
              )
            }
          >
            {({ isActive, isPending }) => (
              <>
                <Icon name={item.icon} className={cn('shrink-0', isActive || isPending ? 'text-brand-light' : 'text-zinc-400')} />
                {t(`backOffice.nav.${item.label}`)}
              </>
            )}
          </NavLink>
        ))}
      </nav>
      <div className="mt-auto flex flex-col gap-3 rounded-2xl border border-zinc-800 bg-surface p-3.5">
        <div className="flex items-center gap-2.5">
          {role === 'owner' && (
            <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-zinc-100 text-ground">
              <Icon name="user" size={18} />
            </span>
          )}
          <span className="flex min-w-0 flex-col gap-0.5">
            <span className="text-15 font-bold">{account.name}</span>
            {account.lines.map((line) => (
              <span key={line} className="text-13 text-zinc-400">
                {line}
              </span>
            ))}
          </span>
        </div>
        <LanguageSelect className="w-full" />
        <LogoutButton />
      </div>
    </>
  )

  return (
    <div className="flex min-h-dvh flex-col pb-[calc(70px+env(safe-area-inset-bottom))] lg:flex-row lg:pb-0">
      <header className="bar-glass sticky top-0 z-20 flex h-16 items-center justify-between gap-3 border-b border-surface-2 pe-2 ps-4 lg:hidden">
        {logo}
        <button
          type="button"
          aria-label={t('backOffice.menu')}
          aria-haspopup="dialog"
          aria-expanded={menuOpen}
          onClick={() => setMenuOpen(true)}
          className="flex size-11 items-center justify-center rounded-xl hover:bg-surface-2 active:bg-surface-2"
        >
          <Icon name="menu" size={26} />
        </button>
      </header>

      <aside className="sticky top-0 flex h-dvh w-60 shrink-0 flex-col gap-[22px] overflow-y-auto border-e border-surface-2 bg-ink px-3 py-[18px] max-lg:hidden">
        <div className="px-1.5">{logo}</div>
        {sidebar()}
      </aside>

      <dialog
        ref={menu}
        aria-label={t('backOffice.menu')}
        onClose={() => setMenuOpen(false)}
        // A click on the dialog itself (not its content) is a click on the backdrop.
        onClick={(event) => event.target === event.currentTarget && setMenuOpen(false)}
        // The drawer sits in the top layer, outside body's safe-area padding, so it keeps clear of the notch and home indicator itself.
        // Its content stays mounted so it has something to show while sliding out; a closed dialog is hidden, also from tests.
        className="dialog-motion dialog-from-start fixed inset-y-0 z-30 my-0 me-auto ms-0 h-dvh max-h-dvh w-[min(300px,86vw)] max-w-none border-e border-surface-2 bg-ink pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] pr-[env(safe-area-inset-right)] pt-0 text-zinc-100 backdrop:bg-black/70 lg:hidden"
      >
        {/* pan-y: vertical drags still scroll the drawer; sideways ones come to the swipe. */}
        <div {...swipe} className="flex min-h-full touch-pan-y flex-col gap-[22px] px-3 py-[18px]">
          <div className="flex items-center justify-between gap-3 ps-1.5">
            {logo}
            <button
              type="button"
              aria-label={t('backOffice.closeMenu')}
              onClick={() => setMenuOpen(false)}
              className="flex size-11 shrink-0 items-center justify-center rounded-xl hover:bg-surface-2 active:bg-surface-2"
            >
              <Icon name="x" size={24} />
            </button>
          </div>
          {sidebar(() => setMenuOpen(false))}
        </div>
      </dialog>

      <main className="flex min-w-0 flex-1 flex-col">
        <Outlet />
      </main>

      <Dock label={roleName} items={nav.slice(0, 4).map((item) => ({ to: item.to, icon: item.icon, label: t(`backOffice.nav.${item.label}`) }))} />
    </div>
  )
}

/** Content area under the page header. */
export function PageBody({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn('flex flex-col gap-5 px-4 pb-10 pt-6 sm:px-7', className)}>{children}</div>
}

/** Page title bar; `children` go on the end side (balance tiles, actions). `back` adds a back button, `crumb` a line above the title. */
export function PageHeader({ title, back, crumb, children }: { title: string; back?: { to: string; label: string }; crumb?: string; children?: ReactNode }) {
  return (
    <header className="flex min-h-[90px] flex-wrap items-center justify-between gap-3 border-b border-surface-2 px-4 py-3.5 sm:px-7">
      <div className="flex items-center gap-3.5">
        {back && (
          <Link
            to={back.to}
            aria-label={back.label}
            className="flex size-11 shrink-0 items-center justify-center rounded-xl border border-zinc-800 bg-surface text-white hover:bg-surface-2"
          >
            <Icon name="chevronLeft" size={20} />
          </Link>
        )}
        <div className="flex flex-col gap-1">
          {crumb && <span className="text-sm text-zinc-400">{crumb}</span>}
          <h1 className="font-display text-44 font-black uppercase leading-none">{title}</h1>
        </div>
      </div>
      {children && <div className="flex flex-wrap items-center gap-2.5">{children}</div>}
    </header>
  )
}
