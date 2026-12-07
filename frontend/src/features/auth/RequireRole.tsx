import { Navigate, Outlet, useLocation } from 'react-router'
import type { Role } from './api'
import { roleHome, useSession } from './session'

/** Renders the child routes only for `role`; everyone else goes to log in or to their own home. */
export function RequireRole({ role }: { role: Role }) {
  const location = useLocation()
  const { data: session } = useSession()

  if (session === undefined) return null
  if (session === null) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  if (session.role !== role) return <Navigate to={roleHome[session.role]} replace />
  return <Outlet />
}
