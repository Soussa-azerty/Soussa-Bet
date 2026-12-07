import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { useSession } from '@/features/auth/session'
import { cn } from '@/shared/lib/cn'
import { posterUrl, type PosterName } from '@/shared/posters'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Icon } from '@/shared/ui/Icon'

// Each strip's Derja lines (spec 2026-11-28 §5): Tunisian in Arabic script and in Latin letters (Arabizi), the same
// in every site language: they're the strip's words. The image has none (generators garble Arabic).
const posters: Array<{ name: Exclude<PosterName, 'casino-jackpot'>; arabic: string; arabizi: string; to: string }> = [
  { name: 'home', arabic: 'مرحبا بيك! العب و ربّح', arabizi: 'Mar7ba bik! El3eb w rabba7', to: '/signup' },
  { name: 'sports', arabic: 'راهن على فريقك و عيش الماتش', arabizi: 'Rahen 3la ferkek w 3ich el match', to: '/sports' },
  { name: 'casino', arabic: 'الجاكبوت يستنّى فيك', arabizi: 'El jackpot yestanna fik', to: '/promotions' },
  { name: 'live', arabic: 'الطاولة حاضرة، إيجا العب', arabizi: 'Ettawla 7adhra, ija el3eb', to: '/live-casino' },
]

/**
 * The banner strips on Home, Sports and Casino (2928×352, mbet216-style), the page's own strip (`lead`) first: one per
 * image the user has added, swiped or scrolled (it snaps to each), with a dot per strip and no scrollbar. The words sit
 * on the strip's empty side; in Arabic the image is mirrored so that side follows the text. None until an image exists.
 */
export function Posters({ lead }: { lead?: PosterName }) {
  const { t } = useTranslation()
  const list = useRef<HTMLUListElement>(null)
  const [active, setActive] = useState(0)
  const { pathname } = useLocation()
  // The join strip only once the session says signed out, so a player never sees it flash while it loads.
  const session = useSession()
  const signedOut = session.isSuccess && session.data?.role !== 'player'
  const shown = posters.flatMap((p) => {
    const src = posterUrl(p.name)
    return src && (signedOut || p.name !== 'home') ? [{ ...p, src }] : []
  })
  shown.sort((a, b) => Number(b.name === lead) - Number(a.name === lead))
  // Not before the session is in: the join strip arriving first would leave the snapped row on the second strip.
  if (session.isPending || !shown.length) return null

  // The strip in view: how far the row has scrolled over one strip's step (scrollLeft is negative in Arabic).
  const onScroll = () => {
    const [el, first, second] = [list.current, list.current?.children[0], list.current?.children[1]]
    if (!el || !(first instanceof HTMLElement) || !(second instanceof HTMLElement)) return
    setActive(Math.round(Math.abs(el.scrollLeft) / Math.abs(second.offsetLeft - first.offsetLeft)))
  }
  // scrollTo, not scrollIntoView: Chrome drops a smooth scrollIntoView in this snapping row.
  const show = (i: number) => {
    const [el, first, target] = [list.current, list.current?.children[0], list.current?.children[i]]
    if (!el || !(first instanceof HTMLElement) || !(target instanceof HTMLElement)) return
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    el.scrollTo({ left: target.offsetLeft - first.offsetLeft, behavior: still ? 'auto' : 'smooth' })
  }

  return (
    <section aria-label={t('player.posters.label')} className="flex flex-col gap-2">
      <ul
        ref={list}
        onScroll={onScroll}
        className="-mx-4 flex snap-x snap-mandatory scroll-px-4 gap-3 overflow-x-auto px-4 [scrollbar-width:none] sm:-mx-6 sm:scroll-px-6 sm:px-6"
      >
        {shown.map((p) => (
          <li key={p.name} className="w-[88%] shrink-0 snap-start sm:w-full">
            <div className="relative h-full overflow-hidden rounded-2xl border border-zinc-800 bg-ground shadow-[0_18px_40px_-24px_rgb(217_31_38/0.6)]">
              <img src={p.src} alt="" width={2928} height={352} className="block h-auto w-full rtl:-scale-x-100" />
              {/* A dotted texture (the jackpot banner's) fills the empty side, fading out before the art. */}
              <div
                aria-hidden
                className="absolute inset-0 bg-[radial-gradient(#2a2a30_1.4px,transparent_1.4px)] bg-[length:18px_18px] [mask-image:linear-gradient(to_right,black_10%,transparent_62%)] max-md:hidden rtl:[mask-image:linear-gradient(to_left,black_10%,transparent_62%)]"
              />
              {/* Below md the strip is too thin for words, so they sit under it; from md, on its empty side. */}
              <div className="flex flex-col items-start gap-3 p-3 md:absolute md:inset-y-0 md:start-0 md:w-[64%] md:flex-row md:items-center md:justify-between md:gap-6 md:p-0 md:ps-[3.5%]">
                <div className="flex min-w-0 flex-col items-start gap-0.5 border-s-4 border-brand ps-3 md:ps-4 xl:gap-1.5">
                  <p
                    lang="aeb"
                    dir="rtl"
                    className="font-display text-base font-black leading-tight drop-shadow-[0_2px_12px_rgb(0_0_0/0.8)] md:text-2xl xl:text-4xl 2xl:text-5xl"
                  >
                    {p.arabic}
                  </p>
                  <p lang="aeb-Latn" dir="ltr" className="text-xs font-bold text-amber-300 md:text-sm xl:text-lg">
                    {p.arabizi}
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-2 md:gap-3">
                  {/* No button that would only reload the page it's on (the sports strip on Sports). */}
                  {p.to !== pathname && (
                    <Link to={p.to} className={buttonClass({ size: 'lg' }, 'shadow-[0_0_24px_rgb(217_31_38/0.55)]')}>
                      {t(`player.posters.${p.name}`)}
                      <Icon name="arrowRight" size={18} className="rtl:-scale-x-100" />
                    </Link>
                  )}
                  <span dir="ltr" className="rounded-full border-2 border-white px-2 py-0.5 text-xs font-extrabold">
                    18+
                  </span>
                </div>
              </div>
            </div>
          </li>
        ))}
      </ul>
      {shown.length > 1 && (
        <div className="flex justify-center gap-1">
          {shown.map((p, i) => (
            <button
              key={p.name}
              type="button"
              aria-label={t('player.posters.show', { n: i + 1, total: shown.length })}
              aria-current={i === active}
              onClick={() => show(i)}
              className="group flex h-6 items-center px-2"
            >
              <span className={cn('h-1.5 rounded-full transition-all', i === active ? 'w-6 bg-brand' : 'w-1.5 bg-zinc-600 group-hover:bg-zinc-400')} />
            </button>
          ))}
        </div>
      )}
    </section>
  )
}
