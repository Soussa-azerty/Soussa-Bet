import { useRef, type ChangeEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useMe, useUploadProof, useVerification } from '@/features/player/account'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { ApiError, errorKey } from '@/shared/api/client'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { Icon } from '@/shared/ui/Icon'

/** The three verification steps: mobile, personal details, proof of address (uploaded straight to storage, then reviewed). */
export default function VerificationPage() {
  const { t } = useTranslation()
  const verification = useVerification()
  const me = useMe().data
  const upload = useUploadProof()
  const addressInput = useRef<HTMLInputElement>(null)
  const v = verification.data
  const done = v?.steps.filter((s) => s.status === 'done').length ?? 0
  const proof = v?.steps.find((s) => s.key === 'proofOfAddress')
  const pick = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (file) upload.mutate(file)
    event.target.value = '' // the same file can be picked again
  }
  const check = (
    <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-green-500 text-[#052e14]">
      <Icon name="check" size={20} />
    </span>
  )
  const step = (n: number, title: string, note: string, isDone: boolean) => (
    <li className="flex items-center gap-4 border-b border-line px-4 py-4 sm:px-5">
      {isDone ? (
        check
      ) : (
        <span className="flex size-[38px] shrink-0 items-center justify-center rounded-full border-2 border-zinc-600 text-17 font-extrabold text-zinc-300">{n}</span>
      )}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <strong className="text-lg">{title}</strong>
        <span className="text-sm text-zinc-400">{note}</span>
      </span>
      {isDone && <span className="rounded-full bg-success-tint px-2.5 py-1 text-13 font-extrabold text-green-400">{t('account.verification.done')}</span>}
    </li>
  )
  const proofNote = () => {
    switch (proof?.status) {
      case 'checking':
        return t('account.verification.checking')
      case 'in_review':
        return t('account.verification.inReview')
      case 'rejected':
        // The check's reasons are keys; a reviewer's are their own words.
        return t('account.verification.rejected', { reason: t(proof.reason ?? '', { defaultValue: proof.reason ?? '' }) })
      default:
        return t('account.verification.steps.addressNote')
    }
  }
  const open = proof?.status === 'checking' || proof?.status === 'in_review'
  const uploadFailed = upload.error instanceof ApiError && upload.error.code === 'UPLOAD_FAILED'

  return (
    <>
      <PlayerTitle title={t('account.nav.verification')} intro={t('account.verification.intro')} />
      {verification.error && <Alert tone="danger" title={t(errorKey(verification.error))} />}
      {v && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3.5 rounded-[20px] border border-danger-line bg-danger-tint px-[22px] py-5">
          <div className="flex flex-[1_1_320px] flex-col gap-2.5">
            <span className="text-19 font-extrabold">{v.complete ? t('account.verification.complete') : t('account.verification.progress', { done, total: 3 })}</span>
            <span
              role="progressbar"
              aria-valuenow={done}
              aria-valuemin={0}
              aria-valuemax={3}
              aria-label={t('account.verification.progressLabel')}
              className="block h-2.5 overflow-hidden rounded-full bg-brand-tint"
            >
              <span className="block h-full rounded-full bg-brand transition-[width]" style={{ width: `${(done / 3) * 100}%` }} />
            </span>
          </div>
        </div>
      )}
      {v && (
        <Card className="overflow-hidden">
          <ol>
            {step(1, t('account.verification.steps.mobile'), t('account.verification.steps.mobileNote'), v.steps[0]?.status === 'done')}
            {step(2, t('account.verification.steps.details'), t('account.verification.steps.detailsNote'), v.steps[1]?.status === 'done')}
            <li className="flex flex-wrap items-center gap-4 px-4 py-4 sm:px-5">
              {proof?.status === 'done' ? (
                check
              ) : (
                <span className="flex size-[38px] shrink-0 items-center justify-center rounded-full border-2 border-zinc-600 text-17 font-extrabold text-zinc-300">3</span>
              )}
              <span className="flex min-w-0 flex-[1_1_200px] flex-col gap-0.5">
                <strong className="text-lg">{t('account.verification.steps.address')}</strong>
                <span className="text-sm text-zinc-400">{proofNote()}</span>
              </span>
              {open && <span className="rounded-full bg-success-tint px-2.5 py-1 text-13 font-extrabold text-green-400">{t('account.verification.received')}</span>}
              {proof?.status !== 'done' && !open && (
                <>
                  {/* The button opens the file picker; the input stays hidden. */}
                  <input
                    ref={addressInput}
                    type="file"
                    accept="image/jpeg,image/png,application/pdf"
                    aria-label={t('account.verification.steps.address')}
                    onChange={pick}
                    className="sr-only"
                    tabIndex={-1}
                  />
                  <Button variant="outline" disabled={upload.isPending} onClick={() => addressInput.current?.click()}>
                    {proof?.status === 'rejected' ? t('account.verification.replace') : t('account.verification.upload')}
                  </Button>
                </>
              )}
            </li>
          </ol>
        </Card>
      )}
      {upload.error && <Alert tone="danger" title={uploadFailed ? t('account.verification.uploadFailed') : t(errorKey(upload.error))} />}
      <Card className="flex items-center gap-4 px-5 py-[18px]">
        <span className="flex size-[46px] shrink-0 items-center justify-center rounded-xl bg-line">
          <Icon name="store" size={22} />
        </span>
        <p className="leading-snug">
          <strong>{t('account.verification.inPerson')}</strong>{' '}
          <span className="text-zinc-300">{t('account.verification.inPersonBody', { counter: me ? `${me.counter.id} · ${me.counter.name}` : '' })}</span>
        </p>
      </Card>
    </>
  )
}
