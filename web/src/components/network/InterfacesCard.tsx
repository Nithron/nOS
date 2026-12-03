/**
 * The addresses nOS answers on: one ruled row per interface it can set
 * (pre-v1 found 131).
 */
import { useQuery } from '@tanstack/react-query'
import { FailedIcon, OkIcon, WarningIcon } from '@/components/icons'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Working } from '@/components/ui/pixel'
import { listInterfaces, networkKeys, type NetInterface } from '@/api/network'

/** Interfaces nOS doesn't set: containers, bridges, tunnels, VPN. */
const NOT_SET = /^(lo|docker|br-|veth|virbr|wg|tun|tap|vnet|cni|flannel)/

export const settable = (i: NetInterface) => !NOT_SET.test(i.name)

function State({ up }: { up: boolean }) {
  return up ? (
    <span className="inline-flex items-center gap-2 text-status-ok-text">
      <OkIcon className="h-4 w-4 text-status-ok" />
      up
    </span>
  ) : (
    <span className="inline-flex items-center gap-2 text-ink">
      <WarningIcon className="h-4 w-4 text-ink" />
      down
    </span>
  )
}

function Detail({ label, value }: { label: string; value?: string }) {
  return (
    <div className="flex gap-2">
      <dt>{label}</dt>
      <dd className="font-mono text-ink">{value || 'none'}</dd>
    </div>
  )
}

interface RowProps {
  iface: NetInterface
  canEdit: boolean
  onEdit: (iface: NetInterface) => void
}

function InterfaceRow({ iface, canEdit, onEdit }: RowProps) {
  const address = iface.ipv4_address?.[0]
  return (
    <li className="grid gap-x-6 gap-y-2 py-3 sm:grid-cols-[minmax(9rem,auto)_1fr_auto] sm:items-start">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="font-mono font-medium">{iface.name}</span>
        <State up={iface.state === 'up'} />
      </div>
      <div className="min-w-0 space-y-1">
        <p className="flex flex-wrap items-baseline gap-x-3">
          <span className="break-all font-mono">{address ?? 'no address'}</span>
          <span>{iface.dhcp ? 'DHCP' : 'Static'}</span>
        </p>
        <dl className="flex flex-col gap-x-5 gap-y-1 text-sm text-muted-foreground sm:flex-row sm:flex-wrap">
          <Detail label="MAC" value={iface.mac_address} />
          <Detail label="Gateway" value={iface.gateway} />
          <Detail label="DNS" value={(iface.dns ?? []).join(' ')} />
        </dl>
      </div>
      {canEdit && (
        <Button
          variant="outline"
          size="sm"
          className="justify-self-start sm:justify-self-end"
          aria-label={`Edit ${iface.name}`}
          onClick={() => onEdit(iface)}
        >
          Edit
        </Button>
      )}
    </li>
  )
}

interface InterfacesCardProps {
  canEdit: boolean
  onEdit: (iface: NetInterface) => void
}

export function InterfacesCard({ canEdit, onEdit }: InterfacesCardProps) {
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: networkKeys.interfaces,
    queryFn: listInterfaces,
  })
  const interfaces = (data ?? []).filter(settable)

  return (
    <Card>
      <CardHeader>
        <CardTitle>Network interfaces</CardTitle>
        <CardDescription>The addresses nOS answers on.</CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="py-6">
            <Working>Reading the interfaces</Working>
          </div>
        ) : error ? (
          <div role="alert" className="flex items-start justify-between gap-4 py-4">
            <div className="flex items-start gap-2">
              <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
              <div>
                <p>Could not read the interfaces.</p>
                {error instanceof Error && error.message && (
                  <p className="mt-1 text-sm text-muted-foreground">{error.message}</p>
                )}
              </div>
            </div>
            <Button variant="outline" size="sm" onClick={() => refetch()}>
              Try again
            </Button>
          </div>
        ) : interfaces.length === 0 ? (
          <p className="py-6">nOS found no interface it can set.</p>
        ) : (
          <ul className="divide-y divide-hairline border-y border-hairline">
            {interfaces.map((i) => (
              <InterfaceRow key={i.name} iface={i} canEdit={canEdit} onEdit={onEdit} />
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}
