import type { FormEvent, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import logo from '@/shared/assets/logo.svg'
import { cn } from '@/shared/lib/cn'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Icon } from '@/shared/ui/Icon'
import { Mascot } from '@/shared/ui/Logo'

const steps = ['account', 'details', 'confirm'] as const

/**
 * The three sign-up steps share this card: the red "Join the pack" panel, the step tracker, then the step's form. The step checks its
 * fields in `onSubmit` and moves on itself; Back is a link.
 * Phones follow the app-style design instead: a header with close, step and progress bar (AuthLayout hides its own), a thin red strip,
 * no card, and the buttons pinned to the bottom.
 */
export function SignupShell({
  step,
  title,
  intro,
  back,
  onSubmit,
  nextLabel,
  children,
}: {
  step: 1 | 2 | 3
  title: string
  intro?: string
  back?: string
  onSubmit: (event: FormEvent) => void
  nextLabel: string
  children: ReactNode
}) {
  const { t } = useTranslation()
  const stepName = t(`auth.signup.stepNames.${steps[step - 1] ?? steps[0]}`)

  return (
    <div className="flex w-full max-w-[1040px] flex-col">
      <header className="flex flex-col gap-2.5 border-b border-surface-2 bg-ink px-3 pb-3 pt-2 md:hidden">
        <div className="flex items-center gap-2">
          <Link to="/" aria-label={t('auth.signup.close')} className="flex size-11 shrink-0 items-center justify-center rounded-xl hover:bg-surface-2">
            <Icon name="x" size={24} />
          </Link>
          <div className="flex min-w-0 flex-1 flex-col">
            <h1 className="font-display text-28 font-black uppercase leading-[1.1]">{t('auth.signup.header')}</h1>
            <span className="text-13 text-zinc-400">
              {t('auth.signup.stepOf', { n: step, total: steps.length })} · {stepName}
            </span>
          </div>
          <img src={logo} alt="" className="h-10 w-auto" />
        </div>
        <div aria-hidden="true" className="grid grid-cols-3 gap-1.5 px-1">
          {steps.map((key, i) => (
            <span key={key} className={cn('h-1 rounded-full', i < step ? 'bg-brand' : 'bg-zinc-800')} />
          ))}
        </div>
      </header>

      <div className="flex flex-1 flex-wrap overflow-hidden rounded-[26px] border border-zinc-800 bg-surface shadow-[0_30px_60px_rgba(0,0,0,0.5)] max-md:flex-col max-md:overflow-visible max-md:rounded-none max-md:border-0 max-md:bg-transparent max-md:shadow-none">
        <section
          aria-labelledby="join-pack"
          className="relative flex flex-[1_1_300px] flex-col gap-4 overflow-hidden bg-[repeating-linear-gradient(-60deg,#d91f26_0_10px,#cf1c23_10px_20px)] p-6 max-md:mx-4 max-md:mt-4 max-md:flex-none max-md:gap-1 max-md:rounded-[18px] max-md:px-4 max-md:py-3.5 sm:p-[34px] md:min-h-[560px]"
        >
          <span className="self-start rounded-md bg-zinc-100 px-2.5 py-1.5 text-xs font-extrabold uppercase tracking-[1.8px] text-ground max-md:hidden">
            {t('auth.signup.newCustomers')}
          </span>
          <h2 id="join-pack" className="font-display text-32 font-black uppercase leading-[0.86] md:text-64">
            {t(step === 3 ? 'auth.signup.almostThere' : 'auth.signup.joinThePack')}
          </h2>
          {/* Steps 1 and 2: from md up the list below says it. */}
          <p className={cn('text-15 leading-snug md:text-17', step < 3 && 'md:hidden')}>{t(step === 3 ? 'auth.signup.almostThereIntro' : 'auth.signup.perks.cashback')}</p>
          {step === 3 ? (
            <div className="mt-auto flex max-w-[62%] flex-col gap-1.5 rounded-[14px] bg-black/50 p-4 max-md:hidden">
              <span className="text-17 font-extrabold">{t('auth.signup.dailyCashback.title')}</span>
              <span className="text-15 leading-snug">{t('auth.signup.dailyCashback.body')}</span>
            </div>
          ) : (
            <ul className="relative z-[1] mt-auto flex max-w-[62%] flex-col gap-2.5 text-15 font-bold max-md:hidden">
              {(['oneAccount', 'tnd', 'cashback'] as const).map((key) => (
                <li key={key} className="flex gap-2">
                  <Icon name="check" size={18} className="mt-0.5 shrink-0" />
                  {t(`auth.signup.perks.${key}`)}
                </li>
              ))}
            </ul>
          )}
          <Mascot className="absolute -bottom-[22px] -end-7 h-[227px] w-auto max-md:hidden" />
        </section>

        <form
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            onSubmit(event)
          }}
          className="flex min-w-0 flex-[2_1_480px] flex-col gap-[18px] px-5 pb-7 pt-6 max-md:basis-auto max-md:px-4 max-md:pb-0 max-md:pt-5 sm:px-10 sm:pt-[30px]"
        >
          <ol aria-label={t('auth.signup.steps')} className="flex items-center gap-3 max-md:hidden">
            {steps.map((key, i) => {
              const n = i + 1
              const state = n < step ? 'done' : n === step ? 'current' : 'todo'
              return (
                <li key={key} aria-current={state === 'current' ? 'step' : undefined} className={cn('flex items-center gap-3', i > 0 && 'flex-1')}>
                  {i > 0 && <span aria-hidden="true" className={cn('h-0.5 flex-1', n <= step ? 'bg-green-500' : 'bg-zinc-700')} />}
                  <span
                    className={cn(
                      'flex items-center gap-2.5 text-base',
                      state === 'current' ? 'font-extrabold text-white' : state === 'done' ? 'font-bold text-zinc-300' : 'font-bold text-zinc-400',
                    )}
                  >
                    <span
                      className={cn(
                        'flex size-[34px] shrink-0 items-center justify-center rounded-full font-extrabold',
                        state === 'done' ? 'bg-green-500 text-[#052e14]' : state === 'current' ? 'bg-brand' : 'border-2 border-zinc-600',
                      )}
                    >
                      {state === 'done' ? <Icon name="check" size={18} /> : n}
                    </span>
                    <span className={cn(state !== 'current' && 'max-sm:sr-only')}>{t(`auth.signup.stepNames.${key}`)}</span>
                  </span>
                </li>
              )
            })}
          </ol>

          <div className="flex flex-col gap-1.5 max-md:hidden">
            <h1 className="font-display text-40 font-black uppercase leading-[0.95] sm:text-46">{title}</h1>
            {intro && <p className="text-zinc-400">{intro}</p>}
          </div>

          {children}

          <div className="mt-auto flex flex-wrap items-center justify-between gap-3 border-t border-zinc-800 pt-4 max-md:sticky max-md:bottom-0 max-md:-mx-4 max-md:flex-col max-md:items-stretch max-md:gap-2.5 max-md:bg-ground max-md:px-4 max-md:pb-[calc(1rem+env(safe-area-inset-bottom))] max-md:pt-3">
            <span className="text-15 text-zinc-400 max-md:hidden">{t('auth.signup.stepOf', { n: step, total: steps.length })}</span>
            <span className="flex gap-2.5">
              {back && (
                <Link to={back} className={buttonClass({ variant: 'outline', size: 'xl' }, 'max-md:flex-1')}>
                  {t('auth.signup.back')}
                </Link>
              )}
              <button type="submit" className={buttonClass({ size: 'xl' }, 'max-md:flex-[2]')}>
                {nextLabel}
                {step < 3 && <Icon name="chevronRight" size={18} />}
              </button>
            </span>
            <p className="text-center text-sm text-zinc-400 md:hidden">
              {t('auth.signup.member')}{' '}
              <Link to="/login" className="font-bold text-white underline underline-offset-2">
                {t('common.logIn')}
              </Link>
            </p>
          </div>
        </form>
      </div>
    </div>
  )
}
