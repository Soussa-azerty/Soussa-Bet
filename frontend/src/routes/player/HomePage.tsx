import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { cn } from '@/shared/lib/cn'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { StarField } from '@/shared/ui/StarField'
import { press } from '@/shared/ui/styles'
import { Posters } from './Posters'

// Two checkerboards: `red` on phones' two columns (the Mobile design: red white / white red / red white), `redWide` on
// wide screens' three (red white red / white red white).
const tiles: Array<{ key: 'sports' | 'inPlay' | 'casino' | 'liveCasino' | 'virtuals' | 'crash'; to: string; icon?: IconName; red: boolean; redWide: boolean }> = [
  { key: 'sports', to: '/sports', icon: 'ball', red: true, redWide: true },
  { key: 'inPlay', to: '/in-play', red: false, redWide: false },
  { key: 'casino', to: '/casino', icon: 'dice', red: false, redWide: true },
  { key: 'liveCasino', to: '/live-casino', icon: 'cards', red: true, redWide: false },
  { key: 'virtuals', to: '/virtuals', icon: 'screen', red: true, redWide: true },
  { key: 'crash', to: '/casino?category=crash', icon: 'trend', red: false, redWide: false },
]

/** Home: pick a category. Six equal tiles, two to a row on phones and three on wide screens. */
export default function HomePage() {
  const { t } = useTranslation()

  return (
    <div className="relative flex-1 overflow-hidden">
      <StarField />
      <div className="relative flex flex-col gap-7 px-4 pb-12 pt-6 sm:px-6 lg:pt-12 2xl:px-10">
        <div className="flex flex-col items-center gap-1.5 text-center">
          <h1 className="font-display text-44 font-black uppercase leading-none drop-shadow-[0_2px_0_rgba(0,0,0,0.6)] sm:text-64">{t('player.home.title')}</h1>
          <p className="text-15 text-zinc-300 sm:text-lg">{t('player.home.intro')}</p>
        </div>
        <Posters />
        <ul className="grid grid-cols-2 gap-3 sm:gap-5 lg:grid-cols-3">
          {tiles.map((tile) => (
            <li key={tile.key}>
              <Link
                to={tile.to}
                className={cn(
                  'flex h-[148px] flex-col justify-between rounded-[22px] p-3.5 shadow-[0_6px_18px_rgba(0,0,0,0.35)] hover:-translate-y-0.5 active:brightness-90 sm:h-[200px] sm:p-6',
                  press,
                  tile.red ? 'bg-brand text-white' : 'bg-zinc-100 text-ground',
                  tile.redWide ? 'lg:bg-brand lg:text-white' : 'lg:bg-zinc-100 lg:text-ground',
                )}
              >
                {tile.icon ? (
                  <Icon
                    name={tile.icon}
                    size={36}
                    className={cn('sm:size-11', tile.red ? 'text-white' : 'text-brand', tile.redWide ? 'lg:text-white' : 'lg:text-brand')}
                  />
                ) : (
                  <span className="flex items-center gap-2">
                    <span aria-hidden="true" className="size-3 rounded-full bg-brand" />
                    <span className="rounded-md bg-brand px-2 py-0.5 text-xs font-extrabold uppercase tracking-[1px] text-white">{t('player.bet.live')}</span>
                  </span>
                )}
                <span className="flex flex-col gap-0.5">
                  <span className="font-display text-30 font-black uppercase leading-none sm:text-44">{t(`player.home.tiles.${tile.key}.title`)}</span>
                  <span
                    className={cn(
                      'text-13 font-semibold sm:text-base',
                      tile.red ? 'text-white/90' : 'text-zinc-700',
                      tile.redWide ? 'lg:text-white/90' : 'lg:text-zinc-700',
                    )}
                  >{t(`player.home.tiles.${tile.key}.caption`)}</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </div>
  )
}
