import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { buttonClass } from '@/shared/ui/buttonClass'

export function NotFoundPage() {
  const { t } = useTranslation()

  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-4 px-4 text-center">
      <h1 className="font-display text-6xl font-black uppercase">{t('common.notFound.title')}</h1>
      <p className="text-zinc-400">{t('common.notFound.body')}</p>
      <Link to="/" className={buttonClass()}>
        {t('common.notFound.home')}
      </Link>
    </main>
  )
}
