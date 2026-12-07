import { Trans, useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useJackpot } from '@/features/casino/api'
import { JackpotCards } from '@/features/casino/JackpotCards'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Mascot } from '@/shared/ui/Logo'
import { StarField } from '@/shared/ui/StarField'
import { StatusDot } from '@/shared/ui/Tag'

const banner = 'relative flex min-h-32 flex-col justify-between gap-2.5 overflow-hidden px-4 py-3.5 text-white sm:min-h-[190px] sm:px-5 sm:py-[18px]'
const tag = 'relative self-start rounded-md bg-zinc-100 px-[9px] py-[5px] text-xs font-extrabold uppercase tracking-[1.6px] text-ground'
const title = 'relative max-w-[60%] font-display text-36 font-black uppercase leading-[0.86] sm:text-58'

/** The daily cashback and the weekly jackpot: the only promotions for now (user, 2026-12-07), so the API's offers aren't read. */
export default function PromotionsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { majorMillimes: major = 0, minorMillimes: minor = 0, wins = [] } = useJackpot().data ?? {}
  // Whole dinars, as on the casino page: never more than there is to win.
  const jackpot = minor + major
  const termsLink = <Link to="/terms" className="font-bold text-brand-light underline" />

  return (
    <>
      <section aria-labelledby="promotions" className="relative overflow-hidden border-b border-surface-2 bg-[#111114]">
        <StarField />
        <div className="relative flex max-w-[640px] flex-col gap-3 px-4 pb-8 pt-8 sm:px-6 lg:pt-10 2xl:px-10">
          <h1 id="promotions" className="font-display text-46 font-black uppercase leading-[0.85] sm:text-80 lg:text-104">
            {t('common.nav.promotions')}
          </h1>
          <p className="text-base text-zinc-200 max-md:hidden lg:text-lg">{t('player.promotions.intro')}</p>
        </div>
      </section>

      <div className="flex w-full flex-col gap-7 px-4 pb-10 pt-6 sm:px-6 lg:pt-[30px] 2xl:px-10">
        <div className="grid items-start gap-6 lg:grid-cols-2">
          <article aria-labelledby="promo-cashback" className="overflow-hidden rounded-[20px] border-2 border-brand bg-surface">
            <div className={`${banner} bg-[linear-gradient(152deg,#d91f26_0_34%,#2a2a30_34%_100%)]`}>
              <span className={tag}>{t('player.promotions.cashback.tag')}</span>
              <h2 id="promo-cashback" className={title}>
                {t('player.casino.dailyCashback')}
              </h2>
              {/* Below xl there's no room beside the title (French); the key terms below say the same. */}
              <span className="absolute bottom-[18px] end-[18px] inline-flex items-center gap-2 rounded-full bg-success-tint px-3 py-1.5 text-13 font-extrabold text-green-400 max-xl:hidden">
                <StatusDot tone="on" />
                {t('player.promotions.cashbackRule')}
              </span>
            </div>
            <div className="flex flex-col gap-2 px-5 pb-5 pt-[18px]">
              <p className="text-22 font-bold leading-tight">{t('player.promotions.cashback.headline')}</p>
              <p className="text-15 text-zinc-400">{t('player.promotions.cashback.body')}</p>
            </div>
            <ul aria-label={t('player.promotions.keyTerms')} className="flex list-disc flex-col gap-2 border-t border-zinc-800 pb-5 pe-5 ps-10 pt-4 text-sm text-zinc-300">
              <li>{t('player.promotions.cashbackTerms.share')}</li>
              <li>{t('player.promotions.cashbackTerms.paid')}</li>
              <li className="font-bold text-white">{t('player.promotions.cashbackTerms.withdrawal')}</li>
              <li>{t('player.promotions.cashbackTerms.products')}</li>
              <li>
                <Trans i18nKey="player.promotions.fullTerms" components={{ terms: termsLink }} />
              </li>
            </ul>
          </article>

          <article aria-labelledby="promo-jackpot" className="overflow-hidden rounded-[20px] border border-zinc-800 bg-surface">
            <div className={`${banner} bg-[repeating-linear-gradient(-55deg,#0b0b0d_0_16px,#3a0d10_16px_32px)]`}>
              <Mascot className="absolute -bottom-2 end-3 h-[118px] w-auto sm:-bottom-4 sm:end-[18px] sm:h-[190px]" />
              <span className={tag}>{t('common.nav.casino')}</span>
              <h2 id="promo-jackpot" className={title}>
                {t('player.casino.jackpotTag')}
              </h2>
            </div>
            <div className="flex flex-col gap-2 px-5 pb-5 pt-[18px]">
              <p className="text-22 font-bold leading-tight">{jackpot ? f.money(fromMillimes(jackpot - (jackpot % 1000))) : t('player.casino.jackpotSoon')}</p>
              <p className="text-15 text-zinc-400">{t(jackpot ? 'player.casino.jackpotBody' : 'player.casino.jackpotSoonBody')}</p>
              <JackpotCards minor={minor} major={major} wins={wins} className="pt-2.5" />
              <Link to="/casino" className={buttonClass({ size: 'lg' }, 'mt-2.5 self-start')}>
                {t('common.nav.casino')}
              </Link>
            </div>
          </article>
        </div>
        <p className="text-center text-sm text-zinc-400">
          <Trans i18nKey="player.promotions.footnote" components={{ terms: termsLink }} />
        </p>
      </div>
    </>
  )
}
