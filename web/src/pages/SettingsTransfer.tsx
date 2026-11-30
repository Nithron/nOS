import { useState } from 'react'
import { DownloadIcon, UploadIcon } from '@/components/icons'
import { PageHeader } from '@/components/ui/page-header'
import { Card } from '@/components/ui/card-enhanced'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { StatusMark } from '@/components/ui/pixel'
import { toast } from '@/components/ui/toast'
import { getErrorMessage } from '@/lib/nos-client'
import {
  configTransferApi,
  SECTION_LABELS,
  type ImportItem,
  type ImportResult,
} from '@/api/configTransfer'

const RESULT_WORDS: Record<ImportItem['result'], string> = {
  created: 'Added',
  updated: 'Set',
  unchanged: 'Already here',
  failed: 'Failed',
}

function ResultTable({ result }: { result: ImportResult }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>What</TableHead>
          <TableHead>{result.dry_run ? 'Would be' : 'Result'}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {result.items.map((it, i) => (
          <TableRow key={`${it.section}-${it.name}-${i}`}>
            <TableCell className="text-sm">
              <span className="text-muted-foreground">
                {SECTION_LABELS[it.section] ?? it.section}
              </span>{' '}
              {it.name}
            </TableCell>
            <TableCell className="text-sm">
              {it.result === 'failed' ? (
                <StatusMark state="failed">{`Failed. ${it.detail ?? ''}`}</StatusMark>
              ) : (
                <>
                  {RESULT_WORDS[it.result]}
                  {it.password ? (
                    <div className="mt-1 text-xs text-muted-foreground">
                      Password:{' '}
                      <code className="font-mono text-foreground select-all">{it.password}</code>
                    </div>
                  ) : it.detail ? (
                    <div className="text-xs text-muted-foreground">{it.detail}</div>
                  ) : null}
                </>
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** Export the settings to a file; import them on a new install (D-12). */
export function SettingsTransfer() {
  const [file, setFile] = useState<{ name: string; data: unknown } | null>(null)
  const [preview, setPreview] = useState<ImportResult | null>(null)
  const [done, setDone] = useState<ImportResult | null>(null)
  const [busy, setBusy] = useState(false)

  const exportNow = async () => {
    try {
      const blob = await configTransferApi.export()
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `nos-settings-${new Date().toISOString().slice(0, 10)}.json`
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) {
      toast.error(getErrorMessage(e))
    }
  }

  const choose = async (f: File | undefined) => {
    setPreview(null)
    setDone(null)
    if (!f) return
    try {
      const data = JSON.parse(await f.text())
      setFile({ name: f.name, data })
      setBusy(true)
      setPreview(await configTransferApi.import(data, true))
    } catch (e) {
      setFile(null)
      toast.error(
        e instanceof SyntaxError ? 'That file is not a nOS settings file.' : getErrorMessage(e),
      )
    } finally {
      setBusy(false)
    }
  }

  const importNow = async () => {
    if (!file) return
    setBusy(true)
    try {
      const r = await configTransferApi.import(file.data, false)
      setDone(r)
      setPreview(null)
      if (r.failed > 0) toast.error(`${r.failed} could not be imported`)
      else toast.success('Settings imported')
    } catch (e) {
      toast.error(getErrorMessage(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Export and import"
        description="Move this nOS's settings to a new install"
      />

      <Card>
        <h3 className="font-medium">Export</h3>
        <p className="mt-1 text-sm text-muted-foreground">
          A file with the users, groups, shares, schedules, host name, time settings, policy,
          appearance and the installed apps. It holds no passwords, two-factor keys, tokens or app
          secrets, and no network settings: those belong to this machine.
        </p>
        <Button className="mt-4" variant="outline" onClick={exportNow}>
          <DownloadIcon className="mr-2 h-4 w-4" aria-hidden />
          Export the settings
        </Button>
      </Card>

      <Card>
        <h3 className="font-medium">Import</h3>
        <p className="mt-1 text-sm text-muted-foreground">
          Choose an exported file. You see what it would change first. New users get a password,
          shown once here, to hand out and change.
        </p>
        <label className="mt-4 inline-flex">
          <input
            type="file"
            accept="application/json,.json"
            className="sr-only"
            onChange={(e) => choose(e.target.files?.[0])}
          />
          <span className="inline-flex cursor-pointer items-center rounded-md border px-4 py-2 text-sm hover:bg-ink/[.09]">
            <UploadIcon className="mr-2 h-4 w-4" aria-hidden />
            Choose a settings file
          </span>
        </label>
        {busy && !preview && !done ? (
          <div className="mt-4 text-sm">
            <StatusMark state="running">Reading the file</StatusMark>
          </div>
        ) : null}
        {preview ? (
          <div className="mt-6 space-y-4">
            <p className="text-sm">{file?.name}: what importing it would do.</p>
            <ResultTable result={preview} />
            <Button onClick={importNow} disabled={busy}>
              {busy ? 'Importing' : 'Import these settings'}
            </Button>
          </div>
        ) : null}
        {done ? (
          <div className="mt-6 space-y-4">
            <p className="text-sm">
              Imported. Copy the new users' passwords now: they aren't shown again.
            </p>
            <ResultTable result={done} />
          </div>
        ) : null}
      </Card>
    </div>
  )
}

export default SettingsTransfer
