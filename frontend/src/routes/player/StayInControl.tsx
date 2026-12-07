import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { cn } from '@/shared/lib/cn'

/** The safer-gambling strip at the bottom of Sports and My bets: 18+, the reminder and a link to the tools. */
export function StayInControl({ className }: { className?: string }) {
  const { t } = useTranslation()
  return (
    <section aria-labelledby="in-control" className={cn('flex flex-wrap items-center gap-x-5 gap-y-3 rounded-[18px] bg-zinc-100 px-5 py-4 text-ground sm:px-6', className)}>
      <span className="flex size-12 shrink-0 items-center justify-center rounded-full border-2 border-ground text-sm font-extrabold" dir="ltr">
        18+
      </span>
      <span className="flex min-w-0 flex-[1_1_280px] flex-col gap-0.5">
        <h2 id="in-control" className="text-17 font-extrabold">
          {t('player.sports.inControl')}
        </h2>
        <span className="text-sm text-zinc-700">{t('player.sports.inControlBody')}</span>
      </span>
      <Link to="/account/safer-gambling" className="inline-flex min-h-11 items-center rounded-xl bg-ground px-5 text-15 font-extrabold text-white hover:bg-surface-2">
        {t('player.sports.saferTools')}
      </Link>
    </section>
  )
}
