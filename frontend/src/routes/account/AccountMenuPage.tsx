import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { LogoutButton } from '@/features/auth/LogoutButton'
import { stepsToDo, useMe, useVerification, useWalletBalances } from '@/features/player/account'
import { fromMillimes } from '@/shared/api/money'
import { useFormat } from '@/i18n/useFormat'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { Tag } from '@/shared/ui/Tag'

type Row = { to: string; icon: IconName; label: string; note?: string; badge?: 'new'; toDo?: number }

function MenuList({ title, rows }: { title: string; rows: Row[] }) {
  const { t } = useTranslation()
  return (
    <nav aria-label={title} className="flex flex-col gap-2">
      <h2 className="text-xs font-extrabold uppercase tracking-[2px] text-zinc-400">{title}</h2>
      <Card className="overflow-hidden">
        <ul>
          {rows.map((row) => (
            <li key={row.to} className="border-t border-line first:border-t-0">
              <Link to={row.to} className="flex min-h-[52px] items-center gap-3.5 px-3.5 py-1.5 transition-colors hover:bg-surface-2 active:bg-surface-2">
                <Icon name={row.icon} className="shrink-0 text-brand-light" />
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="font-bold">{row.label}</span>
                  {row.note && <span className="text-13 text-zinc-400">{row.note}</span>}
                </span>
                {row.badge === 'new' && (
                  <Tag tone="light" small>
                    {t('player.casino.badges.new')}
                  </Tag>
                )}
                {!!row.toDo && (
                  <Tag tone="danger" small>
                    {t('account.nav.toDo', { n: row.toDo })}
                  </Tag>
                )}
                <Icon name="chevronRight" size={18} className="shrink-0 text-zinc-500" />
              </Link>
            </li>
          ))}
        </ul>
      </Card>
    </nav>
  )
}

/** The phone's account hub: profile, balance with deposit / withdraw, then links to every account page. */
export default function AccountMenuPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useMe().data
  const wallet = useWalletBalances().data
  const verification = useVerification().data
  const done = verification?.steps.filter((s) => s.status === 'done').length ?? 0

  return (
    <div className="flex flex-col gap-3.5">
      <section aria-labelledby="profile" className="flex items-center gap-3.5">
        <span className="flex size-14 shrink-0 items-center justify-center rounded-full bg-brand">
          <Icon name="user" size={26} />
        </span>
        <span className="flex min-w-0 flex-col gap-0.5">
          <h1 id="profile" className="font-display text-28 font-black uppercase leading-none">
            {me?.name}
          </h1>
          <span className="text-13 text-zinc-400">{t('account.playerId')}</span>
        </span>
      </section>

      <Card aria-label={t('player.shell.balance')} className="flex flex-col gap-3 p-3.5">
        <div className="flex items-baseline justify-between gap-3">
          <span className="text-xs font-extrabold uppercase tracking-[1.6px] text-zinc-400">{t('player.shell.balance')}</span>
          <span className="font-display text-4xl font-black leading-none tabular-nums">
            {f.amount(fromMillimes((wallet?.cashMillimes ?? 0) + (wallet?.bonusMillimes ?? 0)), { cents: true })} <span className="text-lg">{t('common.tnd')}</span>
          </span>
        </div>
        <div className="grid grid-cols-2 gap-2">
          <Link to="/wallet" className={buttonClass()}>
            {t('player.shell.deposit')}
          </Link>
          <Link to="/wallet/withdraw" className={buttonClass({ variant: 'outline' })}>
            {t('player.wallet.tabs.withdraw')}
          </Link>
        </div>
      </Card>

      <MenuList
        title={t('account.menu.betting')}
        rows={[
          { to: '/my-bets', icon: 'receipt', label: t('player.shell.myBets') },
          { to: '/account/transfers', icon: 'transfers', label: t('account.nav.transfers'), badge: 'new' },
          { to: '/account/game-history', icon: 'dice', label: t('account.nav.gameHistory'), badge: 'new' },
          { to: '/promotions', icon: 'gift', label: t('common.nav.promotions') },
        ]}
      />
      <MenuList
        title={t('player.shell.account')}
        rows={[
          { to: '/account/personal', icon: 'user', label: t('account.nav.personal'), note: t('account.menu.personalNote') },
          { to: '/account/verification', icon: 'shieldCheck', label: t('account.nav.verification'), note: t('account.verification.progress', { done, total: 3 }), toDo: stepsToDo(verification) },
          { to: '/account/security', icon: 'lock', label: t('account.nav.security'), note: t('account.menu.securityNote') },
          { to: '/account/notifications', icon: 'bell', label: t('account.nav.notifications') },
          { to: '/account/safer-gambling', icon: 'pause', label: t('account.nav.safer') },
        ]}
      />
      <LogoutButton />
    </div>
  )
}
