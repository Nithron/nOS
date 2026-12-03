/**
 * The interfaces card with its dialog, the banners for a change that waits,
 * and the panel for one that took this page's address (pre-v1 found 131).
 * The page places the parts: banners above everything, the panel in place
 * of the cards while nOS doesn't answer here.
 */
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from '@/components/ui/toast'
import { getErrorMessage } from '@/lib/nos-client'
import {
  keepChange,
  networkKeys,
  pendingChange,
  revertChange,
  type NetInterface,
} from '@/api/network'
import { InterfaceDialog } from './InterfaceDialog'
import { InterfacesCard } from './InterfacesCard'
import { ChangePanel, KeepingBanner, WaitingBanner } from './NetworkChangeNotice'
import { useNetworkChange } from './useNetworkChange'

export function useInterfaceEditing(isAdmin: boolean) {
  const qc = useQueryClient()
  const [editing, setEditing] = useState<NetInterface | null>(null)
  const change = useNetworkChange(({ iface, address }) => {
    setEditing(null)
    toast.success(
      address ? `Kept. ${iface} is at ${address}.` : `Kept. ${iface} has its new settings.`,
    )
  })
  const { state } = change

  const pending = useQuery({
    queryKey: networkKeys.pending,
    queryFn: pendingChange,
    refetchInterval: (q) => (q.state.data?.pending ? 5_000 : 30_000),
  })
  const settle = () => {
    qc.invalidateQueries({ queryKey: networkKeys.pending })
    qc.invalidateQueries({ queryKey: networkKeys.interfaces })
  }
  const keep = useMutation({
    mutationFn: keepChange,
    onSuccess: (r) => toast.success(`Kept. ${r.interface} has its new settings.`),
    onError: (e) => toast.error(getErrorMessage(e)),
    onSettled: settle,
  })
  const revert = useMutation({
    mutationFn: revertChange,
    onSuccess: (r) => toast.success(`The previous settings of ${r.interface} are back.`),
    onError: (e) => toast.error(getErrorMessage(e)),
    onSettled: settle,
  })

  const busy = state.kind === 'applying'
  const moved = state.kind === 'moved'
  const waiting = pending.data?.pending && pending.data.interface && pending.data.revert_at

  const banners = (
    <>
      {state.kind === 'keeping' && <KeepingBanner iface={state.iface} />}
      {state.kind === 'back' && <ChangePanel state={state} />}
      {state.kind !== 'keeping' && !moved && waiting && (
        <WaitingBanner
          iface={pending.data!.interface!}
          revertAt={Date.parse(pending.data!.revert_at!)}
          canAct={isAdmin}
          busy={keep.isPending || revert.isPending}
          onKeep={() => keep.mutate()}
          onRevert={() => revert.mutate()}
        />
      )}
    </>
  )

  const card = (
    <InterfacesCard
      canEdit={isAdmin}
      onEdit={(i) => {
        change.dismiss()
        setEditing(i)
      }}
    />
  )

  const dialogOpen =
    editing && (state.kind === 'idle' || state.kind === 'applying' || state.kind === 'failed')
  const dialog = dialogOpen ? (
    <InterfaceDialog
      key={editing.name}
      iface={editing}
      busy={busy}
      failure={state.kind === 'failed' ? state.message : undefined}
      onApply={(c) => change.apply(editing.name, c)}
      onClose={() => {
        setEditing(null)
        change.dismiss()
      }}
    />
  ) : null

  return { banners, card, dialog, moved, panel: moved ? <ChangePanel state={state} /> : null }
}
