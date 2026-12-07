import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { artFor, kindKey, useGames } from '@/features/casino/api'
import { cn } from '@/shared/lib/cn'
import { GameArt } from '@/shared/ui/GameArt'
import { Icon } from '@/shared/ui/Icon'

/** Row of four landscape casino tiles under the sports lists: the catalogue's featured games first. Live tables open their own game page, like the casino games. */
export function CasinoPicks() {
  const { t } = useTranslation()
  const games = useGames().data ?? []
  const picks = [...games.filter((game) => game.featured), ...games.filter((game) => !game.featured)].slice(0, 4)
  return (
    <section aria-labelledby="casino-picks" className="flex flex-col gap-3.5">
      <div className="flex items-center justify-between gap-3">
        <h2 id="casino-picks" className="font-display text-28 font-black uppercase leading-none">
          {t('player.sports.casinoPicks')}
        </h2>
        <Link to="/casino" className="text-sm font-extrabold hover:text-brand-light">
          {t('player.sports.openCasino')}
        </Link>
      </div>
      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {picks.map((game) => {
          // Crash games keep the designs' dark tile with a rising line.
          const art = game.kind === 'crash' ? 'dark' : artFor(game.slug)
          return (
            <li key={game.slug} className="flex min-w-0 flex-col gap-1.5">
              <Link to={`/games/${game.slug}`} className="relative block overflow-hidden rounded-[14px] border border-zinc-800">
                <GameArt art={art} className="aspect-[16/11]" />
                {art === 'dark' && <Icon name="trend" size={64} className="absolute end-3 top-2 text-brand" />}
                <span className={cn('absolute inset-x-3 bottom-2.5 font-display text-2xl font-black uppercase leading-[0.9]', art === 'ring' ? 'text-ground' : 'text-white')}>
                  {game.title}
                </span>
              </Link>
              <span className="truncate text-13 text-zinc-400">{t(`player.casino.kinds.${kindKey(game)}`, { provider: game.provider })}</span>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
