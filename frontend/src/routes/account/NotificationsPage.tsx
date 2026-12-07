import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMe, useNotifications, useSavePreferences, type Preferences, type PreferencesPatch } from '@/features/player/account'
import { errorKey } from '@/shared/api/client'
import { useFormat } from '@/i18n/useFormat'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { Switch } from '@/shared/ui/Choice'
import { StatusDot } from '@/shared/ui/Tag'

const channels = ['sms', 'email', 'push'] as const
const topics = ['security', 'cashback', 'money', 'bets', 'live', 'offers'] as const
// In-app notifications' templates (the API's) and the words for each; any other shows its topic.
const templates: Record<string, 'verificationRejected' | 'cashback' | 'noCashback' | 'jackpot'> = {
  verification_rejected: 'verificationRejected',
  cashback_paid: 'cashback',
  cashback_skipped: 'noCashback',
  jackpot_won: 'jackpot',
}
const dots: Record<string, string> = { security: 'bg-brand', cashback: 'bg-green-500' }

/** Notification channels per topic (saved to the API; security always goes by SMS) and the latest in-app notifications. */
export default function NotificationsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useMe().data
  const notifications = useNotifications()
  const save = useSavePreferences()
  const [edits, setEdits] = useState<PreferencesPatch>({})
  const [saved, setSaved] = useState(false)
  const prefs = notifications.data?.preferences
  const isOn = (topic: keyof Preferences, c: (typeof channels)[number]) => (topic === 'security' ? undefined : edits[topic]?.[c]) ?? prefs?.[topic][c] ?? false
  const turn = (topic: keyof Preferences, c: (typeof channels)[number], on: boolean) => {
    if (topic === 'security') return
    setEdits({ ...edits, [topic]: { ...edits[topic], [c]: on } })
    setSaved(false)
  }
  const digits = me?.mobile.replace(/^\+216/, '') ?? ''
  // A jackpot win's data is {tier, amountMillimes}: the tier's name and the amount in the reader's language.
  const jackpotWords = (data: object) => {
    const { tier, amountMillimes } = data as { tier?: unknown; amountMillimes?: unknown }
    if (typeof amountMillimes !== 'number') return {}
    return { tier: t(`player.jackpotWin.${tier === 'major' ? 'major' : 'minor'}`), amount: f.money(fromMillimes(amountMillimes), { cents: true }) }
  }

  return (
    <>
      <PlayerTitle title={t('account.nav.notifications')} intro={t('account.notifications.intro')} />

      <div className="flex flex-wrap items-start gap-[18px]">
        <Card className="min-w-0 flex-[3_1_460px] overflow-hidden">
          <form
            aria-label={t('account.notifications.settings')}
            onSubmit={(event) => {
              event.preventDefault()
              save.mutate(edits, {
                onSuccess: () => {
                  setEdits({})
                  setSaved(true)
                },
              })
            }}
          >
            <div className="overflow-x-auto">
              <table className="data-table min-w-[460px]">
                <thead>
                  <tr>
                    <th scope="col">{t('account.notifications.topic')}</th>
                    {channels.map((c) => (
                      <th key={c} scope="col" className="text-center">
                        {t(`account.notifications.channels.${c}`)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {topics.map((topic) => (
                    <tr key={topic}>
                      <th scope="row" className="font-normal">
                        <span className="block text-17 font-bold">{t(`account.notifications.topics.${topic}.title`)}</span>
                        <span className="mt-0.5 block text-sm font-normal text-zinc-400">
                          {topic === 'live' ? (
                            <>
                              <span className="inline-flex items-center gap-1.5">
                                <StatusDot tone="live" />
                                {t('account.notifications.topics.live.kickOff')}
                              </span>{' '}
                              ·{' '}
                              <span className="inline-flex items-center gap-1.5">
                                <StatusDot tone="on" />
                                {t('account.notifications.topics.live.finishes')}
                              </span>
                            </>
                          ) : (
                            t(`account.notifications.topics.${topic}.body`)
                          )}
                        </span>
                      </th>
                      {channels.map((c) => {
                        const always = topic === 'security' && c === 'sms'
                        const label = t('account.notifications.by', { topic: t(`account.notifications.topics.${topic}.title`), channel: t(`account.notifications.channels.${c}`) })
                        return (
                          <td key={c} className="text-center">
                            <Switch label={always ? `${label} (${t('account.notifications.alwaysOn')})` : label} checked={always || isOn(topic, c)} onChange={(on) => turn(topic, c, on)} disabled={always} />
                          </td>
                        )
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {save.error && (
              <div className="border-t border-zinc-800 px-5 pt-4">
                <Alert tone="danger" title={t(errorKey(save.error))} />
              </div>
            )}
            {saved && (
              <div className="border-t border-zinc-800 px-5 pt-4">
                <Alert tone="success" title={t('account.saved')} />
              </div>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-800 px-5 py-4">
              <span className="text-sm text-zinc-400">
                {t('account.notifications.sendTo', { mobile: ltr(`+216 •• ••• ${digits.slice(-3)}`), email: me?.email ?? '—' })}
              </span>
              <Button type="submit" size="lg" disabled={save.isPending}>
                {t('account.save')}
              </Button>
            </div>
          </form>
        </Card>

        <Card aria-labelledby="recent" className="min-w-0 flex-[2_1_280px] overflow-hidden">
          <h2 id="recent" className="px-[18px] pb-2 pt-4 text-xl font-extrabold">
            {t('account.notifications.recentTitle')}
          </h2>
          <ul>
            {(notifications.data?.items ?? []).map((n) => (
              <li key={n.id} className="flex gap-3 border-t border-line px-[18px] py-[13px] first:border-t-0">
                <span aria-hidden="true" className={`mt-[7px] size-[9px] shrink-0 rounded-full ${dots[n.topic] ?? 'bg-zinc-400'}`} />
                <span className="flex min-w-0 flex-col gap-[3px]">
                  <span className="text-15 leading-snug">
                    {templates[n.template]
                      ? t(`account.notifications.recent.${templates[n.template]!}`, { ...(n.data as Record<string, string>), ...jackpotWords(n.data), defaultValue: '' })
                      : t(`account.notifications.topics.${n.topic}.title`)}
                  </span>
                  <span className="text-13 text-zinc-400">{f.dateTime(n.createdAt)}</span>
                </span>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </>
  )
}
