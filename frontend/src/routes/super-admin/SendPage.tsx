import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSendContext } from '@/features/office/queries'
import { SendFunds } from '@/features/transfers/SendFunds'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { BalanceTile } from '@/shared/ui/Stat'

/** Super admin sends funds to an admin's counter, or takes some back; an admin's request shows on top. */
export default function SendPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const context = useSendContext()

  return (
    <>
      <PageHeader title={t('backOffice.nav.send')}>
        {context.data && <BalanceTile label={t('backOffice.myBalance')} value={f.money(fromMillimes(context.data.balanceMillimes))} />}
      </PageHeader>
      <PageBody>
        <SendFunds
          balanceLabel={t('backOffice.myBalance')}
          stepLabel={t('superAdmin.send.stepAdmin')}
          recentFooter={
            <Link to="/super-admin/transfers" className="text-brand-light">
              {t('superAdmin.overview.openTransfers')}
            </Link>
          }
        />
      </PageBody>
    </>
  )
}
