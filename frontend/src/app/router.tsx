import type { ComponentType } from 'react'
import { Navigate, type RouteObject } from 'react-router'
import type { Role } from '@/features/auth/api'
import { RequireRole } from '@/features/auth/RequireRole'
import { AuthLayout } from '@/layouts/AuthLayout'
import { BackOfficeLayout, type NavItem } from '@/layouts/BackOfficeLayout'
import { AccountLayout } from '@/layouts/AccountLayout'
import { PlayerLayout } from '@/layouts/PlayerLayout'
import { ForgotPasswordPage } from '@/routes/auth/ForgotPasswordPage'
import { LoginPage } from '@/routes/auth/LoginPage'
import { NotFoundPage } from '@/routes/NotFoundPage'
import type { IconName } from '@/shared/ui/Icon'
import { RouteError } from './RouteError'
import { RouteProgress } from './RouteProgress'

type PageModule = () => Promise<{ default: ComponentType }>

/** Loads a screen only when it is visited, so players never download back-office code. */
const page = (load: PageModule) => ({ lazy: async () => ({ Component: (await load()).default }) })

type BackOfficePage = { path: string; label: NavItem['label']; icon: IconName; load: PageModule; inNav?: boolean }

/** One back-office area: guard + shell + pages. The page list is also the sidebar, so the two can't drift apart. */
function backOffice(role: Exclude<Role, 'player'>, base: string, pages: [BackOfficePage, ...BackOfficePage[]]): RouteObject {
  return {
    path: base,
    element: <RequireRole role={role} />,
    children: [
      {
        element: (
          <BackOfficeLayout
            nav={pages.filter((p) => p.inNav !== false).map(({ path, label, icon }) => ({ to: `/${base}/${path}`, label, icon }))}
          />
        ),
        children: [
          { index: true, element: <Navigate to={pages[0].path} replace /> },
          ...pages.map(({ path, load }) => ({ path, ...page(load) })),
        ],
      },
    ],
  }
}

export const routes: RouteObject[] = [
  {
    element: <RouteProgress />,
    errorElement: <RouteError />,
    children: [
      {
        element: <AuthLayout />,
        children: [
          { path: 'login', element: <LoginPage /> },
          { path: 'forgot-password', element: <ForgotPasswordPage /> },
          { path: 'signup', ...page(() => import('@/routes/auth/SignupAccountPage')) },
          { path: 'signup/details', ...page(() => import('@/routes/auth/SignupDetailsPage')) },
          { path: 'signup/verify', ...page(() => import('@/routes/auth/SignupConfirmPage')) },
        ],
      },
      {
        element: <PlayerLayout />,
        children: [
          { index: true, ...page(() => import('@/routes/player/HomePage')) },
          { path: 'sports', ...page(() => import('@/routes/player/SportsPage')) },
          { path: 'in-play', ...page(() => import('@/routes/player/InPlayPage')) },
          { path: 'casino', ...page(() => import('@/routes/player/CasinoPage')) },
          { path: 'live-casino', ...page(() => import('@/routes/player/LiveCasinoPage')) },
          { path: 'virtuals', ...page(() => import('@/routes/player/VirtualsPage')) },
          { path: 'promotions', ...page(() => import('@/routes/player/PromotionsPage')) },
          { path: 'games/:slug', ...page(() => import('@/routes/player/GamePage')) },
          ...['terms', 'privacy', 'help'].map((path) => ({ path, ...page(() => import('@/routes/player/InfoPage')) })),
          {
            element: <RequireRole role="player" />,
            children: [
              { path: 'my-bets', ...page(() => import('@/routes/player/MyBetsPage')) },
              { path: 'wallet', ...page(() => import('@/routes/player/DepositPage')) },
              { path: 'wallet/withdraw', ...page(() => import('@/routes/player/WithdrawPage')) },
              { path: 'wallet/deposits/:ref', ...page(() => import('@/routes/player/DepositReturnPage')) },
              { path: 'wallet/cash-out-code', ...page(() => import('@/routes/player/CashOutCodePage')) },
              {
                path: 'account',
                element: <AccountLayout />,
                children: [
                  { index: true, ...page(() => import('@/routes/account/AccountMenuPage')) },
                  { path: 'personal', ...page(() => import('@/routes/account/PersonalPage')) },
                  { path: 'verification', ...page(() => import('@/routes/account/VerificationPage')) },
                  { path: 'transfers', ...page(() => import('@/routes/account/TransfersPage')) },
                  { path: 'game-history', ...page(() => import('@/routes/account/GameHistoryPage')) },
                  { path: 'safer-gambling', ...page(() => import('@/routes/account/SaferGamblingPage')) },
                  { path: 'security', ...page(() => import('@/routes/account/SecurityPage')) },
                  { path: 'notifications', ...page(() => import('@/routes/account/NotificationsPage')) },
                ],
              },
            ],
          },
        ],
      },
      backOffice('owner', 'owner', [
        { path: 'overview', label: 'overview', icon: 'overview', load: () => import('@/routes/owner/OverviewPage') },
        { path: 'add-funds', label: 'addFunds', icon: 'plusCircle', load: () => import('@/routes/owner/AddFundsPage') },
        { path: 'send', label: 'send', icon: 'arrowRight', load: () => import('@/routes/owner/SendPage') },
        { path: 'network', label: 'network', icon: 'network', load: () => import('@/routes/owner/NetworkPage') },
        { path: 'network/new', label: 'network', icon: 'network', load: () => import('@/routes/owner/CreateSuperAdminPage'), inNav: false },
        { path: 'accounts', label: 'accounts', icon: 'lock', load: () => import('@/routes/owner/AccountsPage') },
        { path: 'verifications', label: 'verifications', icon: 'shieldCheck', load: () => import('@/routes/owner/VerificationsPage') },
        { path: 'rtp', label: 'rtp', icon: 'chart', load: () => import('@/routes/owner/RtpPage') },
        { path: 'jackpot', label: 'jackpot', icon: 'gift', load: () => import('@/routes/owner/JackpotPage') },
        // The super admins' report pages, over the whole network (piece 6).
        { path: 'gaming', label: 'gaming', icon: 'chart', load: () => import('@/routes/super-admin/GamingPage') },
        { path: 'gaming/:game', label: 'gaming', icon: 'chart', load: () => import('@/routes/super-admin/GameDetailPage'), inNav: false },
        { path: 'transfers', label: 'transfers', icon: 'transfers', load: () => import('@/routes/super-admin/TransfersPage') },
        { path: 'ledger', label: 'ledger', icon: 'ledger', load: () => import('@/routes/owner/LedgerPage') },
        { path: 'settings', label: 'settings', icon: 'sliders', load: () => import('@/routes/owner/SettingsPage') },
        { path: 'settings/password', label: 'settings', icon: 'sliders', load: () => import('@/routes/owner/ChangePasswordPage'), inNav: false },
      ]),
      backOffice('super_admin', 'super-admin', [
        { path: 'overview', label: 'overview', icon: 'overview', load: () => import('@/routes/super-admin/OverviewPage') },
        { path: 'send', label: 'send', icon: 'arrowRight', load: () => import('@/routes/super-admin/SendPage') },
        { path: 'admins', label: 'admins', icon: 'shop', load: () => import('@/routes/super-admin/AdminsPage') },
        { path: 'admins/new', label: 'admins', icon: 'shop', load: () => import('@/routes/super-admin/CreateAdminPage'), inNav: false },
        { path: 'transfers', label: 'transfers', icon: 'transfers', load: () => import('@/routes/super-admin/TransfersPage') },
        { path: 'gaming', label: 'gaming', icon: 'chart', load: () => import('@/routes/super-admin/GamingPage') },
        { path: 'gaming/:game', label: 'gaming', icon: 'chart', load: () => import('@/routes/super-admin/GameDetailPage'), inNav: false },
        { path: 'ledger', label: 'ledger', icon: 'ledger', load: () => import('@/routes/super-admin/LedgerPage') },
      ]),
      backOffice('admin', 'admin', [
        { path: 'counter', label: 'counter', icon: 'counter', load: () => import('@/routes/admin/CounterTopUpPage') },
        { path: 'counter/cash-out', label: 'counter', icon: 'counter', load: () => import('@/routes/admin/CounterCashOutPage'), inNav: false },
        { path: 'counter/code', label: 'counter', icon: 'counter', load: () => import('@/routes/admin/CounterCodePage'), inNav: false },
        { path: 'create-player', label: 'createPlayer', icon: 'userPlus', load: () => import('@/routes/admin/CreatePlayerPage') },
        { path: 'players', label: 'players', icon: 'users', load: () => import('@/routes/admin/PlayersPage') },
        { path: 'transfers', label: 'transfers', icon: 'transfers', load: () => import('@/routes/admin/TransfersPage') },
        { path: 'games', label: 'games', icon: 'chart', load: () => import('@/routes/admin/GamesPage') },
        { path: 'games/:game', label: 'games', icon: 'chart', load: () => import('@/routes/super-admin/GameDetailPage'), inNav: false },
        { path: 'ledger', label: 'ledger', icon: 'ledger', load: () => import('@/routes/admin/LedgerPage') },
      ]),
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]
