import { useTranslation } from 'react-i18next'
import { Link, Outlet, useLocation } from 'react-router'
import { LanguageSelect } from '@/i18n/LanguageSelect'
import { BRAND } from '@/shared/config'
import { cn } from '@/shared/lib/cn'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Icon } from '@/shared/ui/Icon'
import { Logo, Mascot } from '@/shared/ui/Logo'
import { StarField } from '@/shared/ui/StarField'

/**
 * Log in, forgot password and sign-up: starry backdrop, brand top-left, "Join now" top-right ("Log in" on the sign-up steps).
 * Phones follow the app-style designs: a close button and "Create account" up top, the mascot above the card, the language
 * picker at the bottom; the sign-up steps draw their own phone header (SignupShell).
 */
export function AuthLayout() {
  const { t } = useTranslation()
  const onSignup = useLocation().pathname.startsWith('/signup')

  return (
    // overflow-clip, not hidden: hidden would stop the sign-up buttons sticking to the bottom on phones.
    <div className="relative flex min-h-dvh flex-col overflow-clip">
      <StarField top />
      <header className={cn('relative flex flex-wrap items-center justify-between gap-3 px-4 py-[18px] sm:px-7', onSignup && 'max-md:hidden')}>
        <Link to="/" className="max-md:hidden">
          <Logo />
        </Link>
        <Link to="/" aria-label={t('auth.signup.close')} className="flex size-11 items-center justify-center rounded-xl bg-ink hover:bg-surface-2 md:hidden">
          <Icon name="x" size={24} />
        </Link>
        <span className="flex items-center gap-3 text-15 text-zinc-300">
          <LanguageSelect className="max-md:hidden" />
          {onSignup ? (
            <>
              <span className="hidden sm:inline">{t('auth.signup.member')}</span>
              <Link to="/login" className={buttonClass({ variant: 'outline' })}>
                {t('common.logIn')}
              </Link>
            </>
          ) : (
            <>
              <span className="hidden md:inline">{t('common.newHere')}</span>
              <Link to="/signup" className={buttonClass({}, 'max-md:hidden')}>
                {t('common.joinNow')}
              </Link>
              <Link to="/signup" className={buttonClass({ variant: 'outline' }, 'bg-ink md:hidden')}>
                {t('auth.signup.header')}
              </Link>
            </>
          )}
        </span>
      </header>
      <main
        className={cn(
          'relative flex flex-1 items-center justify-center px-4 pb-12 pt-3 sm:px-6',
          onSignup ? 'max-md:items-stretch max-md:p-0' : 'max-md:flex-col max-md:gap-5 max-md:pb-6',
        )}
      >
        {!onSignup && (
          <div className="flex flex-col items-center gap-1 md:hidden">
            <Mascot className="h-[118px] w-auto" />
            <span className="font-display text-34 font-black uppercase leading-none tracking-[1px]">{BRAND}</span>
          </div>
        )}
        <Outlet />
      </main>
      <footer className="relative flex justify-center px-4 pb-6 md:hidden">
        <LanguageSelect />
      </footer>
    </div>
  )
}
