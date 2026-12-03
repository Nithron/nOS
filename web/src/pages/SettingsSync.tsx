/**
 * NithronSync: what syncs, and where its settings are. (pre-v1 #94: this
 * page saved pause, bandwidth and share choices under a device id nobody
 * has, and no device ever read them; after a failed load, Save wrote empty
 * settings. Those settings live on each device; the shares that sync are
 * each share's own setting.)
 */
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { ChevronRightIcon, EncryptionIcon, FailedIcon, NoticeIcon, OpenExternalIcon, SyncedFolderIcon } from '@/components/icons';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { listSyncShares, formatBytes, syncKeys } from '@/api/sync';

/** The client guide, on GitHub until the documentation site is published. */
const CLIENT_GUIDE = 'https://github.com/Nithron/nOS/blob/main/docs/sync/client-setup.md';

function SharesCard() {
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: syncKeys.shares(),
    queryFn: listSyncShares,
  });
  const shares = data?.shares ?? [];

  return (
    <Card>
      <CardHeader>
        <CardTitle>Shares that sync</CardTitle>
        <CardDescription>
          The shares you may read with sync on. Sync is turned on or off in each share&apos;s settings
          (Shares, then the share, then Sync).
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <p className="py-6 text-muted-foreground">Loading the shares</p>
        ) : error ? (
          <div role="alert" className="flex items-start justify-between gap-4 py-4">
            <div className="flex items-start gap-2">
              <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
              <div>
                <p>Could not load the shares.</p>
                {error instanceof Error && error.message && (
                  <p className="mt-1 text-sm text-muted-foreground">{error.message}</p>
                )}
              </div>
            </div>
            <Button variant="outline" size="sm" onClick={() => refetch()}>
              Try again
            </Button>
          </div>
        ) : shares.length === 0 ? (
          <div className="py-6">
            <p className="font-medium">No share syncs</p>
            <p className="mt-1 text-sm text-muted-foreground">
              Turn sync on in a share&apos;s settings, or create a share first.
            </p>
          </div>
        ) : (
          <ul className="divide-y divide-hairline border-y border-hairline">
            {shares.map((share) => (
              <li key={share.share_id} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-3">
                <span className="flex min-w-0 items-center gap-3">
                  <SyncedFolderIcon className="h-5 w-5 shrink-0 text-ink" />
                  <span className="break-words font-medium">{share.share_name}</span>
                </span>
                <span className="shrink-0 whitespace-nowrap font-mono text-sm text-muted-foreground tabular-nums">
                  {share.file_count.toLocaleString()} files, {formatBytes(share.total_size)}
                </span>
              </li>
            ))}
          </ul>
        )}
        <Link to="/shares" className="mt-4 inline-block">
          <Button variant="outline">
            Shares
            <ChevronRightIcon className="ml-1 h-4 w-4" />
          </Button>
        </Link>
      </CardContent>
    </Card>
  );
}

export default function SettingsSync() {
  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="screen-title">NithronSync</h1>
          <p className="text-muted-foreground">Files kept in step between nOS and your computers and phones.</p>
        </div>
        <Link to="/settings/sync/devices">
          <Button variant="outline">
            Devices
            <ChevronRightIcon className="ml-1 h-4 w-4" />
          </Button>
        </Link>
      </div>

      <SharesCard />

      <Card>
        <CardHeader>
          <CardTitle>Set on each device</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2 text-sm">
          <p>
            Pausing, the bandwidth limit and syncing on a metered connection are each device&apos;s own settings: in
            the desktop app&apos;s Settings, or in the sync daemon&apos;s configuration file. The phone app checks its
            kept files about every 15 minutes, and uploads photos on Wi-Fi unless you allow mobile data.
          </p>
          <p className="text-muted-foreground">To stop a device syncing for good, revoke it under Devices.</p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Security</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="flex items-start gap-3">
            <EncryptionIcon className="mt-0.5 h-5 w-5 text-ink" />
            <div className="space-y-1 text-sm">
              <p className="font-medium">Encrypted connections</p>
              <p>
                Devices talk to nOS over HTTPS and accept only this server&apos;s key. Files are stored unencrypted on
                nOS.
              </p>
              <p className="text-muted-foreground">
                A device&apos;s token lasts 90 days, and the device renews it on its own.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Get the apps</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm">
            The desktop app (Windows, Linux, macOS), the sync daemon and the Android app are not published as
            installers yet; each change to nOS builds them on GitHub. The client guide says how to get and pair them.
          </p>
          <a href={CLIENT_GUIDE} target="_blank" rel="noopener noreferrer" className="inline-block">
            <Button variant="outline">
              Client guide
              <OpenExternalIcon className="ml-2 h-4 w-4" />
            </Button>
          </a>
          <div className="flex items-start gap-3 text-sm">
            <NoticeIcon className="mt-0.5 h-5 w-5 text-ink" />
            <p>
              File managers can open a share over WebDAV at <code className="font-mono">/dav/&lt;share id&gt;</code>,
              with a device&apos;s token as the password.
            </p>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
