import { useTranslation } from 'react-i18next'
import { cn } from '@/shared/lib/cn'
import { Icon } from '@/shared/ui/Icon'
import { isLanguage, languages } from '.'

export function LanguageSelect({ className }: { className?: string }) {
  const { t, i18n } = useTranslation()

  return (
    <label className={cn('relative inline-flex items-center', className)}>
      <span className="sr-only">{t('common.language')}</span>
      <Icon name="globe" size={16} className="pointer-events-none absolute start-3 text-zinc-400" />
      <select
        value={isLanguage(i18n.language) ? i18n.language : 'en'}
        onChange={(event) => void i18n.changeLanguage(event.target.value)}
        className="h-11 w-full cursor-pointer appearance-none rounded-xl border border-zinc-700 bg-surface ps-9 pe-4 text-sm font-bold text-zinc-100 hover:bg-surface-2"
      >
        {Object.entries(languages).map(([code, { name }]) => (
          <option key={code} value={code} lang={code}>
            {name}
          </option>
        ))}
      </select>
    </label>
  )
}
