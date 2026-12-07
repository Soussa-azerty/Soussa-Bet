import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useDeposit } from '@/features/player/payments'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { Alert } from '@/shared/ui/Alert'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'

/** Wallet · back from the payment provider's page: the deposit's status, asked for until the provider has answered (spec §5.14). */
export default function DepositReturnPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { ref = '' } = useParams()
  const deposit = useDeposit(ref)
  const d = deposit.data
  const amount = d ? f.money(fromMillimes(d.amountMillimes), { cents: true }) : ''

  return (
    <div className="mx-auto flex w-full max-w-[640px] flex-col gap-[22px] px-4 pb-14 pt-4 sm:px-6 lg:pt-8">
      <h1 className="font-display text-46 font-black uppercase leading-[0.9]">{t('player.wallet.deposit.returnTitle')}</h1>
      <Card className="flex flex-col gap-3.5 p-[22px]">
        {deposit.error && <Alert tone="danger" title={t(errorKey(deposit.error))} />}
        {d?.status === 'pending' && (
          <div role="status" className="flex flex-col gap-1">
            <span className="text-lg font-bold">{t('player.wallet.deposit.waiting')}</span>
            <span className="text-15 text-zinc-400">{t('player.wallet.deposit.waitingBody')}</span>
          </div>
        )}
        {d?.status === 'succeeded' && (
          <Alert tone="success" title={t('player.wallet.deposit.done', { amount })}>
            {t('player.wallet.deposit.doneBody', { ref: d.ref })}
          </Alert>
        )}
        {d?.status === 'failed' && (
          <Alert tone="danger" title={t('player.wallet.deposit.failed')}>
            {t('player.wallet.deposit.failedBody')}
          </Alert>
        )}
        <Link to="/wallet" className={buttonClass()}>
          {t('player.wallet.deposit.back')}
        </Link>
      </Card>
    </div>
  )
}
