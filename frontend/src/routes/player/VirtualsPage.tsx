import { useTranslation } from 'react-i18next'
import { PlayerTitle } from '@/layouts/AccountLayout'

/** Virtual sports have no provider or backend (removed in M10): the page only says they're coming. */
export default function VirtualsPage() {
  const { t } = useTranslation()
  return (
    <div className="w-full px-4 pb-14 pt-6 sm:px-6 2xl:px-10">
      <PlayerTitle title={t('common.nav.virtuals')} intro={t('player.home.tiles.virtuals.caption')} />
    </div>
  )
}
