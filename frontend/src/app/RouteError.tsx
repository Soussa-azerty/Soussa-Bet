import { useTranslation } from 'react-i18next'
import { isRouteErrorResponse, useRouteError } from 'react-router'
import { NotFoundPage } from '@/routes/NotFoundPage'
import { Button } from '@/shared/ui/Button'

/** Last line of defence: any render or loading error lands here instead of a blank screen. */
export function RouteError() {
  const { t } = useTranslation()
  const error = useRouteError()
  if (isRouteErrorResponse(error) && error.status === 404) return <NotFoundPage />

  return (
    <main role="alert" className="flex min-h-dvh flex-col items-center justify-center gap-4 px-4 text-center">
      <h1 className="font-display text-5xl font-black uppercase">{t('common.crash.title')}</h1>
      <p className="text-zinc-400">{t('common.crash.body')}</p>
      <Button onClick={() => window.location.reload()}>{t('common.crash.reload')}</Button>
    </main>
  )
}
