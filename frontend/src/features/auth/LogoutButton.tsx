import { useTranslation } from 'react-i18next'
import { Button } from '@/shared/ui/Button'
import { useLogout } from './session'

export function LogoutButton({ className }: { className?: string }) {
  const { t } = useTranslation()
  const logout = useLogout()

  return (
    <>
      <Button variant="outline" className={className} disabled={logout.isPending} onClick={() => logout.mutate()}>
        {logout.isPending ? t('common.loggingOut') : t('common.logOut')}
      </Button>
      {logout.isError && (
        <p role="alert" className="text-13 font-semibold text-brand-light">
          {t('common.logOutFailed')}
        </p>
      )}
    </>
  )
}
