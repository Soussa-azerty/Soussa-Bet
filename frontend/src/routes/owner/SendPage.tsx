import { useTranslation } from 'react-i18next'
import { useNetwork, useSendContext } from '@/features/office/queries'
import { SendFunds } from '@/features/transfers/SendFunds'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { BalanceTile } from '@/shared/ui/Stat'

/** Owner sends reserve funds to a super admin, or takes some back. */
export default function SendPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const context = useSendContext()
  const network = useNetwork()
  const summary = (id: string) => {
    const sa = network.data?.superAdmins.find((s) => s.id === id)
    return sa && t('backOffice.saSummary', { admins: sa.admins?.length ?? 0, players: f.count(sa.players) })
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.send')}>
        {context.data && <BalanceTile label={t('backOffice.ownerReserve')} value={f.money(fromMillimes(context.data.balanceMillimes))} />}
      </PageHeader>
      <PageBody>
        <SendFunds balanceLabel={t('owner.send.yourReserve')} stepLabel={t('owner.send.stepSuperAdmin')} meta={summary} shortName={(sa) => sa.id} withNote />
      </PageBody>
    </>
  )
}
