import { useState } from 'react'
import { AddIcon, CopyIcon, DeleteIcon, KeyIcon } from '@/components/icons'
import { PageHeader } from '@/components/ui/page-header'
import { Card } from '@/components/ui/card-enhanced'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toast } from '@/components/ui/toast'
import { confirmAction } from '@/components/ui/confirm'
import { formatDateTime } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import {
  AREA_LABELS,
  EXPIRY_CHOICES,
  scopesFrom,
  useApiTokenMutations,
  useApiTokens,
  type ApiToken,
} from '@/api/tokens'

type Level = 'none' | 'read' | 'write'

/** NewTokenDialog picks a name, a level per area and an expiry, then shows the value once. */
function NewTokenDialog({ areas, onClose }: { areas: string[]; onClose: () => void }) {
  const { create } = useApiTokenMutations()
  const [name, setName] = useState('')
  const [levels, setLevels] = useState<Record<string, Level>>(() =>
    Object.fromEntries(areas.map((a) => [a, 'none' as Level])),
  )
  const [expires, setExpires] = useState('90d')
  const [value, setValue] = useState<string | null>(null)
  const scopes = scopesFrom(levels)

  const make = () =>
    create.mutate(
      { name: name.trim(), scopes, expires: expires === 'never' ? '' : expires },
      { onSuccess: (r) => setValue(r.value), onError: (e) => toast.error(getErrorMessage(e)) },
    )

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value ?? '')
      toast.success('Token copied')
    } catch {
      toast.error('Could not copy; select the token and copy it by hand')
    }
  }

  if (value) {
    return (
      <Dialog open onOpenChange={(o) => !o && onClose()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Token for {name.trim()}</DialogTitle>
            <DialogDescription>
              Copy it now: nOS keeps only a fingerprint of it and can't show it again.
            </DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2">
            <Input
              readOnly
              value={value}
              className="font-mono text-xs"
              onFocus={(e) => e.target.select()}
              aria-label="API token"
            />
            <Button variant="outline" onClick={copy} title="Copy">
              <CopyIcon className="h-4 w-4" aria-hidden />
              <span className="sr-only">Copy the token</span>
            </Button>
          </div>
          <p className="text-sm text-muted-foreground">
            Send it as <code className="font-mono">Authorization: Bearer …</code>.
          </p>
          <DialogFooter>
            <Button onClick={onClose}>Done</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    )
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New API token</DialogTitle>
          <DialogDescription>
            For a service such as Nithron Intelligence or a script. It acts as you, only in the
            areas you allow; users, network, updates and sign-in stay closed to it.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="token-name">Name</Label>
            <Input
              id="token-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="nAI"
              maxLength={64}
            />
          </div>
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium">Access</legend>
            {areas.map((area) => (
              <div key={area} className="flex items-center justify-between gap-3">
                <span className="text-sm">{AREA_LABELS[area] ?? area}</span>
                <Select
                  value={levels[area]}
                  onValueChange={(v) => setLevels((l) => ({ ...l, [area]: v as Level }))}
                >
                  <SelectTrigger
                    className="w-[150px]"
                    aria-label={`Access to ${AREA_LABELS[area] ?? area}`}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">None</SelectItem>
                    <SelectItem value="read">Read</SelectItem>
                    <SelectItem value="write">Read and change</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            ))}
          </fieldset>
          <div className="flex items-center justify-between gap-3">
            <Label htmlFor="token-expiry">Expires after</Label>
            <Select value={expires} onValueChange={setExpires}>
              <SelectTrigger id="token-expiry" className="w-[150px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {EXPIRY_CHOICES.map((c) => (
                  <SelectItem key={c.value} value={c.value}>
                    {c.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={make} disabled={create.isPending || !name.trim() || scopes.length === 0}>
            {create.isPending ? 'Creating…' : 'Create token'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function scopeSummary(t: ApiToken): string {
  const write = new Set(t.scopes.filter((s) => s.endsWith(':write')).map((s) => s.split(':')[0]))
  return t.scopes
    .filter((s) => s.endsWith(':read'))
    .map((s) => s.split(':')[0])
    .map((a) => `${AREA_LABELS[a] ?? a}${write.has(a) ? ' (change)' : ''}`)
    .join(', ')
}

/** API tokens: non-browser access for services, made and revoked by administrators. */
export function ApiTokens() {
  const { data, isLoading, error, refetch } = useApiTokens()
  const { revoke } = useApiTokenMutations()
  const [creating, setCreating] = useState(false)
  const tokens = data?.tokens

  const remove = async (t: ApiToken) => {
    const ok = await confirmAction({
      title: `Revoke ${t.name}?`,
      description: 'Anything using this token loses access at once.',
      action: 'Revoke token',
    })
    if (!ok) return
    revoke.mutate(t.id, {
      onSuccess: () => toast.success(`${t.name} revoked`),
      onError: (e) => toast.error(getErrorMessage(e)),
    })
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="API tokens"
        description="Access for services and scripts, without a browser"
        actions={
          <Button onClick={() => setCreating(true)} disabled={!data}>
            <AddIcon className="mr-2 h-4 w-4" aria-hidden />
            New token
          </Button>
        }
      />
      <Card
        isLoading={isLoading}
        error={error ? getErrorMessage(error) : null}
        onRetry={() => refetch()}
      >
        {tokens && tokens.length === 0 && (
          <div className="flex items-start gap-3 text-sm text-muted-foreground">
            <KeyIcon className="mt-0.5 h-5 w-5 shrink-0" aria-hidden />
            <p>No tokens yet. Make one for each service, so you can revoke it on its own.</p>
          </div>
        )}
        {tokens && tokens.length > 0 && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Access</TableHead>
                <TableHead>Last used</TableHead>
                <TableHead>Expires</TableHead>
                <TableHead className="text-right">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tokens.map((t) => (
                <TableRow key={t.id}>
                  <TableCell>
                    <div className="font-medium">{t.name}</div>
                    <div className="text-xs text-muted-foreground">
                      Made {formatDateTime(t.created_at)}
                    </div>
                  </TableCell>
                  <TableCell className="text-sm">{scopeSummary(t)}</TableCell>
                  <TableCell className="text-sm">
                    {t.last_used_at ? (
                      <>
                        {formatDateTime(t.last_used_at)}
                        {t.last_used_ip && (
                          <div className="font-mono text-xs text-muted-foreground">
                            {t.last_used_ip}
                          </div>
                        )}
                      </>
                    ) : (
                      'Never'
                    )}
                  </TableCell>
                  <TableCell className="text-sm">
                    {t.expires_at ? formatDateTime(t.expires_at) : 'Never'}
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => remove(t)}
                        disabled={revoke.isPending}
                        title="Revoke"
                      >
                        <DeleteIcon className="h-4 w-4 text-destructive" aria-hidden />
                        <span className="sr-only">Revoke {t.name}</span>
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>
      {creating && data && <NewTokenDialog areas={data.areas} onClose={() => setCreating(false)} />}
    </div>
  )
}

export default ApiTokens
