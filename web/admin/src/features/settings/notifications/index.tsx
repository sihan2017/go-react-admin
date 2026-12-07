import { useI18n } from '@/i18n'
import { ContentSection } from '../components/content-section'
import { NotificationsForm } from './notifications-form'

export function SettingsNotifications() {
  const { t } = useI18n()
  return (
    <ContentSection
      title={t('settings.notificationsTitle')}
      desc={t('settings.notificationsDesc')}
    >
      <NotificationsForm />
    </ContentSection>
  )
}
