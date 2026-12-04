/**
 * Settings > Notifications (pre-v1 F-11, drawn by the site session): the
 * channels first (with none, alerts reach only the bell), then what nOS
 * watches, then the recent alerts.
 */
import { PageHeader } from '@/components/ui/page-header'
import { ChannelsCard } from '@/components/alerts/ChannelsCard'
import { WatchesCard } from '@/components/alerts/WatchesCard'
import { RecentAlertsCard } from '@/components/alerts/RecentAlertsCard'

export default function SettingsNotifications() {
  return (
    <div className="space-y-6">
      <PageHeader title="Notifications" description="What nOS watches, and where it tells you." />
      <ChannelsCard />
      <WatchesCard />
      <RecentAlertsCard />
    </div>
  )
}
