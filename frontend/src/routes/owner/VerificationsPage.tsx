import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDecideVerification, useVerificationQueue } from '@/features/player/account'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { errorKey } from '@/shared/api/client'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { TextField } from '@/shared/ui/TextField'

/**
 * The reviewer's queue (the owner while O7 is open): each proof of address the upload check passed, with a short-lived
 * link to the checked copy. Approve completes the player's verification; Reject needs the reason the player sees.
 */
export default function VerificationsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const queue = useVerificationQueue()
  const decide = useDecideVerification()
  const [reasons, setReasons] = useState<Record<string, string>>({})
  const items = queue.data?.items ?? []
  const error = queue.error ?? decide.error

  return (
    <>
      <PageHeader title={t('backOffice.nav.verifications')} />
      <PageBody>
        <p className="text-15 text-zinc-400">{t('owner.verifications.intro')}</p>
        {error && <Alert tone="danger" title={t(errorKey(error))} />}
        {queue.isSuccess && !items.length && <p className="text-15 text-zinc-400">{t('owner.verifications.empty')}</p>}
        <ul className="flex flex-col gap-3.5">
          {items.map((d) => (
            <li key={d.id}>
              <Card className="flex flex-col gap-3 px-5 py-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <span className="flex flex-col gap-0.5">
                    <strong className="text-lg">
                      {d.player.name} · {d.player.id}
                    </strong>
                    <span className="text-sm text-zinc-400">
                      {d.player.counter} · {t('owner.verifications.sent', { date: f.dateTime(d.submittedAt) })}
                    </span>
                  </span>
                  {d.url && (
                    <a href={d.url} target="_blank" rel="noreferrer noopener" className="text-15 font-bold text-brand-light underline">
                      {t('owner.verifications.open')}
                    </a>
                  )}
                </div>
                <TextField label={t('owner.verifications.reason')} value={reasons[d.id] ?? ''} onChange={(event) => setReasons({ ...reasons, [d.id]: event.target.value })} />
                <div className="flex flex-wrap gap-2.5">
                  <Button disabled={decide.isPending} onClick={() => decide.mutate({ id: d.id, approve: true })}>
                    {t('owner.verifications.approve')}
                  </Button>
                  <Button
                    variant="outline"
                    disabled={decide.isPending || !reasons[d.id]?.trim()}
                    onClick={() => decide.mutate({ id: d.id, approve: false, reason: reasons[d.id]?.trim() })}
                  >
                    {t('owner.verifications.reject')}
                  </Button>
                </div>
              </Card>
            </li>
          ))}
        </ul>
        {decide.data && <Alert tone="success" title={t(decide.data.status === 'approved' ? 'owner.verifications.approved' : 'owner.verifications.rejected')} />}
      </PageBody>
    </>
  )
}
