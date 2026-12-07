import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink, useMatch } from 'react-router'
import { useWallet } from '@/features/player/wallet'
import { useFormat } from '@/i18n/useFormat'
import { cn } from '@/shared/lib/cn'
import { Icon, type IconName } from '@/shared/ui/Icon'

/** "Wallet" title, the balances and the Deposit · Withdraw · History tabs shared by the wallet pages. */
export function WalletHeader({ bonusNote, highlightWithdrawable = false, className }: { bonusNote: string; highlightWithdrawable?: boolean; className?: string }) {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useWallet()
  const big = (value: number) => (
    <span className="font-display text-44 font-black leading-none tabular-nums lg:text-60">
      {f.amount(value, { cents: true })} <span className="text-22 lg:text-30">{t('common.tnd')}</span>
    </span>
  )

  return (
    <div className={cn('flex flex-col gap-[22px]', className)}>
      <h1 className="font-display text-46 font-black uppercase leading-[0.9] lg:text-72">{t('player.wallet.title')}</h1>
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fit,minmax(260px,1fr))] sm:gap-4">
        <div className="col-span-full flex flex-col gap-2 rounded-[20px] bg-[repeating-linear-gradient(-60deg,#d91f26_0_14px,#cf1c23_14px_28px)] px-6 pb-7 pt-6 sm:col-span-1">
          <span className="text-sm font-extrabold uppercase tracking-[1.6px]">{t('player.wallet.total')}</span>
          {big(wallet.balance)}
        </div>
        <div className={cn('flex flex-col gap-2 rounded-[20px] bg-surface px-4 pb-5 pt-4 sm:px-6 sm:pb-7 sm:pt-6', !wallet.bonus && 'max-sm:col-span-full', highlightWithdrawable ? 'border-2 border-zinc-100' : 'border border-zinc-800')}>
          <span className="text-xs font-extrabold uppercase tracking-[1.6px] text-zinc-400 sm:text-sm">{t('player.wallet.withdrawable')}</span>
          {big(wallet.withdrawable)}
        </div>
        {/* No promotion gives bonus money for now, so it only shows to a player who holds some. */}
        {wallet.bonus > 0 && (
          <div className="flex flex-col gap-2 rounded-[20px] bg-zinc-100 px-4 pb-5 pt-4 text-ground sm:px-6 sm:pb-7 sm:pt-6">
            <span className="text-xs font-extrabold uppercase tracking-[1.6px] text-zinc-700 sm:text-sm">{t('player.wallet.bonus')}</span>
            {big(wallet.bonus)}
            <span className="text-13 text-zinc-700 sm:text-15">{bonusNote}</span>
          </div>
        )}
      </div>
      {wallet.loaded && (
        <p className="text-15 text-zinc-300">
          {t('player.wallet.wonThisMonth', { paid: f.money(Math.floor(wallet.monthlyPaid)), cap: f.money(wallet.monthlyCap) })}
        </p>
      )}
    </div>
  )
}

export function WalletTabs() {
  const { t } = useTranslation()
  // A cash-out code is a way of withdrawing: its design lights the Withdraw tab.
  const onCode = useMatch('/wallet/cash-out-code') !== null
  const tabs = [
    { to: '/wallet', label: t('player.wallet.tabs.deposit') },
    { to: '/wallet/withdraw', label: t('player.wallet.tabs.withdraw') },
    { to: '/account/transfers', label: t('player.wallet.tabs.history') },
  ]
  return (
    <nav aria-label={t('player.wallet.title')} className="flex gap-1 self-start rounded-[14px] border border-zinc-800 bg-ink p-[5px] max-sm:w-full">
      {tabs.map((tab) => (
        <NavLink
          key={tab.to}
          to={tab.to}
          end
          className={({ isActive }) =>
            cn(
              'flex h-[46px] items-center justify-center rounded-[10px] px-6 text-17 font-bold max-sm:flex-1 max-sm:px-2',
              isActive || (onCode && tab.to === '/wallet/withdraw') ? 'bg-brand text-white' : 'text-zinc-200 hover:bg-surface',
            )
          }
        >
          {tab.label}
        </NavLink>
      ))}
    </nav>
  )
}

/** Payment method as a card-sized radio; the icon box and ring turn red when picked. `tile` stacks it into a small square on phones. */
export function MethodCard({
  name,
  icon,
  title,
  detail,
  checked,
  onChange,
  tile = false,
}: {
  name: string
  icon: IconName
  title: string
  detail: ReactNode
  checked: boolean
  onChange: () => void
  tile?: boolean
}) {
  return (
    <label
      className={cn(
        'relative flex cursor-pointer gap-3.5 rounded-[14px] border-2 border-zinc-800 bg-surface px-4 py-3.5 has-checked:border-brand has-checked:bg-brand-wash has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-brand-light',
        tile ? 'flex-col max-sm:gap-1.5 max-sm:p-3 sm:flex-row sm:items-center' : 'items-center',
      )}
    >
      <input type="radio" name={name} checked={checked} onChange={onChange} className="peer sr-only" />
      <span className={cn('flex shrink-0 items-center justify-center rounded-[10px] bg-line peer-checked:bg-brand', tile ? 'size-[34px] sm:size-11' : 'size-11')}>
        <Icon name={icon} size={22} />
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className={cn('font-extrabold leading-tight', tile ? 'text-sm sm:text-17' : 'text-17')}>{title}</span>
        <span className={cn('text-zinc-400', tile ? 'text-xs sm:text-sm' : 'text-sm')}>{detail}</span>
      </span>
      {!tile && (
        <span aria-hidden="true" className="flex size-6 shrink-0 items-center justify-center rounded-full border-2 border-zinc-600 peer-checked:border-brand sm:hidden">
          <span className="size-3 rounded-full bg-brand opacity-0 [label:has(:checked)_&]:opacity-100" />
        </span>
      )}
    </label>
  )
}

/** Label / value line in a summary ("Method · Bank card"). */
export function SummaryLine({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex justify-between gap-3 border-t border-dashed border-zinc-700 pt-3 text-15">
      <span className="text-zinc-400">{label}</span>
      <span className="text-end font-bold">{children}</span>
    </div>
  )
}
