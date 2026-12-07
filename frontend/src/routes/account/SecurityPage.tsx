import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { LogoutButton } from '@/features/auth/LogoutButton'
import { useMySessions, type MySessions } from '@/features/player/account'
import { BRAND } from '@/shared/config'
import { useFormat } from '@/i18n/useFormat'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { ltr } from '@/shared/lib/bidi'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { Icon } from '@/shared/ui/Icon'
import { StatusDot, Tag, type TagTone } from '@/shared/ui/Tag'

type Result = MySessions['recent'][number]['result']
const resultTone: Record<Result, TagTone> = {
  signedIn: 'success',
  refused: 'sent',
  loggedOut: 'dark',
  signedOutElsewhere: 'dark',
  ipChanged: 'dark',
  deviceChanged: 'dark',
  ended: 'dark',
}

/** One device, one IP per device (brief §04). Players can't change their password; they request a reset. */
export default function SecurityPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const sessions = useMySessions().data
  const here = sessions?.thisDevice

  return (
    <>
      <PlayerTitle title={t('account.nav.security')} intro={t('account.security.intro')} />

      <div className="flex flex-wrap gap-[18px]">
        <Card aria-labelledby="signed-in" className="flex min-w-0 flex-[1_1_320px] flex-col gap-3.5 px-[22px] py-5">
          <h2 id="signed-in" className="text-xl font-extrabold">
            {t('account.security.signedInNow')}
          </h2>
          <div className="flex items-center gap-3.5">
            <span className="flex size-[50px] shrink-0 items-center justify-center rounded-xl bg-success-tint text-green-400">
              <Icon name="monitor" size={26} />
            </span>
            <span className="flex min-w-0 flex-col gap-0.5">
              <strong className="text-lg">{t('account.security.thisDevice', { device: here?.label ?? '' })}</strong>
              <span className="text-15 text-zinc-400">IP {ltr(here?.ip ?? '')}</span>
              <span className="inline-flex items-center gap-1.5 text-15 font-bold text-green-400">
                <StatusDot tone="on" />
                {here && t('account.security.activeSince', { time: f.dateTime(here.since) })}
              </span>
            </span>
          </div>
          <div className="self-start">
            <LogoutButton />
          </div>
        </Card>

        <Card aria-labelledby="password" className="flex min-w-0 flex-[1_1_320px] flex-col gap-3.5 px-[22px] py-5">
          <h2 id="password" className="text-xl font-extrabold">
            {t('auth.password')}
          </h2>
          <p className="text-15 leading-snug text-zinc-300">{t('account.security.passwordNote', { brand: BRAND })}</p>
          <span className="text-15 text-zinc-400">
            {t('account.security.lastReset')} <strong className="text-zinc-100">{f.dateTime('2026-10-17T17:52:00Z')}</strong> · PW-0418
          </span>
          <Link to="/forgot-password" className={buttonClass({}, 'self-start')}>
            {t('account.security.requestReset')}
          </Link>
        </Card>
      </div>

      <section
        aria-label={t('account.security.howItWorks')}
        className="flex gap-3 rounded-2xl border border-zinc-800 bg-surface-2 px-[18px] py-4 text-15 leading-snug"
      >
        <Icon name="phone" size={22} className="shrink-0 text-brand-light" />
        <span>
          <strong>{t('account.security.oneDevice.title')}</strong> <span className="text-zinc-300">{t('account.security.oneDevice.body')}</span>
        </span>
      </section>

      <Card aria-labelledby="activity" className="overflow-hidden">
        <div className="flex items-center justify-between gap-3 border-b border-zinc-800 px-5 py-4">
          <h2 id="activity" className="text-xl font-extrabold">
            {t('account.security.recent')}
          </h2>
          <span className="text-sm text-zinc-400">{t('player.myBets.dates.last7')}</span>
        </div>
        <div className="overflow-x-auto">
          <table className="data-table min-w-[600px]">
            <thead>
              <tr>
                <th scope="col">{t('account.cols.when')}</th>
                <th scope="col">{t('account.cols.device')}</th>
                <th scope="col">IP</th>
                <th scope="col">{t('account.cols.result')}</th>
              </tr>
            </thead>
            <tbody>
              {(sessions?.recent ?? []).map((row) => (
                <tr key={row.at + row.result}>
                  <td className="whitespace-nowrap">{f.dateTime(row.at)}</td>
                  <td>{row.device?.label ?? '—'}</td>
                  <td className="text-zinc-400">{ltr(row.ip)}</td>
                  <td>
                    <Tag tone={resultTone[row.result]}>
                      {t(`account.security.results.${row.result}`)}
                    </Tag>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="border-t border-zinc-800 px-5 py-3.5 text-15 text-zinc-300">
          {t('account.security.dontRecognise')}{' '}
          <Link to="/forgot-password" className="font-bold text-brand-light">
            {t('account.security.requestReset')}
          </Link>{' '}
          {t('account.security.signsOutAll')}
        </p>
      </Card>
    </>
  )
}
