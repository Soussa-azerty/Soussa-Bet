import { Outlet, useNavigation } from 'react-router'

/**
 * Root of every page: a thin red bar across the top while the next screen's code loads (screens load lazily),
 * so on a slow connection a tap shows at once that it registered. The animation's delay keeps it hidden on fast loads.
 */
export function RouteProgress() {
  const loading = useNavigation().state === 'loading'
  return (
    <>
      {loading && <div aria-hidden="true" className="fixed inset-x-0 top-0 z-50 h-[3px] origin-left animate-route-progress bg-brand rtl:origin-right" />}
      <Outlet />
    </>
  )
}
