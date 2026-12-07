import { Trans, useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { BRAND } from '@/shared/config'
import { Card } from '@/shared/ui/Card'
import { Icon } from '@/shared/ui/Icon'

const sections = {
  terms: ['operator', 'account', 'money', 'bets', 'safer', 'changes'],
  privacy: ['collect', 'why', 'who', 'keep', 'rights'],
} as const

const questions = ['deposit', 'withdraw', 'cashback', 'password', 'device', 'verify'] as const

const link = 'font-bold text-brand-light underline'

/**
 * Terms, Privacy and Help centre (footer links). Not designed yet (brief §07): the structure is real, the legal text stays [PLACEHOLDERS]
 * until the operator supplies it.
 */
export default function InfoPage() {
  const { t } = useTranslation()
  const page = useLocation().pathname.slice(1) as 'terms' | 'privacy' | 'help'
  const body =
    page === 'terms'
      ? sections.terms.map((key) => [key, t(`player.info.terms.sections.${key}.title`), t(`player.info.terms.sections.${key}.body`, { brand: BRAND })] as const)
      : sections.privacy.map((key) => [key, t(`player.info.privacy.sections.${key}.title`), t(`player.info.privacy.sections.${key}.body`, { brand: BRAND })] as const)

  return (
    <div className="mx-auto flex w-full max-w-[900px] flex-col gap-[18px] px-4 pb-14 pt-4 sm:px-6 lg:pt-8">
      <PlayerTitle title={t(`player.info.${page}.title`)} intro={t(`player.info.${page}.intro`, { brand: BRAND })} />

      {page === 'help' ? (
        <>
          <Card className="overflow-hidden">
            {questions.map((q) => (
              <details key={q} className="group border-t border-line first:border-t-0">
                <summary className="flex min-h-[60px] cursor-pointer list-none items-center justify-between gap-3 px-5 py-3 text-17 font-bold hover:bg-surface-2 [&::-webkit-details-marker]:hidden">
                  {t(`player.info.help.questions.${q}.q`)}
                  <Icon name="chevronDown" size={18} className="shrink-0 transition-transform group-open:rotate-180" />
                </summary>
                <p className="px-5 pb-4 text-15 leading-relaxed text-zinc-300">
                  <Trans
                    i18nKey={`player.info.help.questions.${q}.a`}
                    components={{
                      wallet: <Link to="/wallet" className={link} />,
                      withdraw: <Link to="/wallet/withdraw" className={link} />,
                      promotions: <Link to="/promotions" className={link} />,
                      reset: <Link to="/forgot-password" className={link} />,
                      security: <Link to="/account/security" className={link} />,
                      verify: <Link to="/account/verification" className={link} />,
                    }}
                  />
                </p>
              </details>
            ))}
          </Card>
          <Card aria-labelledby="contact-h" className="flex flex-col gap-2 p-5">
            <h2 id="contact-h" className="text-xl font-extrabold">
              {t('player.info.help.contactTitle')}
            </h2>
            <p className="text-15 text-zinc-300">{t('player.info.help.contactBody')}</p>
            <p className="font-bold">[SUPPORT LINE] · [SUPPORT EMAIL]</p>
            <Link to="/account/safer-gambling" className={`${link} self-start text-15`}>
              {t('player.sports.saferTools')}
            </Link>
          </Card>
        </>
      ) : (
        <Card className="flex flex-col gap-6 p-5 sm:p-[22px]">
          {body.map(([key, title, text], i) => (
            <section key={key} aria-labelledby={`${page}-${key}`} className="flex flex-col gap-2">
              <h2 id={`${page}-${key}`} className="text-xl font-extrabold">
                {i + 1}. {title}
              </h2>
              <p className="text-15 leading-relaxed text-zinc-300">{text}</p>
            </section>
          ))}
          <p className="border-t border-zinc-800 pt-4 text-sm text-zinc-400">{t('player.info.updated')}</p>
        </Card>
      )}
    </div>
  )
}
