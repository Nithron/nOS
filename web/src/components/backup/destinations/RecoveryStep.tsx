/**
 * The one thing the user must do when a cloud destination is added (pre-v1
 * F-10, part c): save its recovery text. It is shown once, held only in
 * this component, and never put in storage, a log or an address.
 */
import { useEffect, useRef, useState } from 'react'
import { Mark } from '@/components/ui/pixel'
import { FailedIcon } from '@/components/icons'
import { recoveryFileName } from './cloudModel'

interface RecoveryStepProps {
  name: string
  text: string
  given: Date
  /** Records that it was saved; rejects with the reason. */
  onDone: () => Promise<void>
}

export function RecoveryStep({ name, text, given, onDone }: RecoveryStepProps) {
  const heading = useRef<HTMLHeadingElement>(null)
  const [saved, setSaved] = useState(false)
  const [copied, setCopied] = useState('')
  const [state, setState] = useState<
    { kind: 'idle' } | { kind: 'saving' } | { kind: 'failed'; message: string }
  >({ kind: 'idle' })

  useEffect(() => heading.current?.focus(), [])
  // Leaving the page asks the browser's own question.
  useEffect(() => {
    const ask = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = ''
    }
    window.addEventListener('beforeunload', ask)
    return () => window.removeEventListener('beforeunload', ask)
  }, [])

  const download = () => {
    const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }))
    const a = document.createElement('a')
    a.href = url
    a.download = recoveryFileName(name, given)
    a.click()
    URL.revokeObjectURL(url)
  }
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setCopied('Copied')
    } catch {
      setCopied('Not copied: select the text and copy it.')
    }
  }
  const done = async () => {
    if (!saved || state.kind === 'saving') return
    setState({ kind: 'saving' })
    try {
      await onDone()
    } catch (e) {
      setState({ kind: 'failed', message: e instanceof Error ? e.message : String(e) })
    }
  }

  return (
    <div className="space-y-4">
      <p className="flex items-center gap-2 text-sm">
        <Mark state="ok" />
        {name} is added.
      </p>
      <h3 ref={heading} tabIndex={-1} className="text-lg font-[560] outline-none">
        Save the recovery text now
      </h3>
      <div className="space-y-1 text-sm">
        <p>
          It holds the keys that encrypt your copies. Without it, the copies of a lost NAS cannot be
          read by anyone.
        </p>
        <p className="flex items-center gap-2">
          <Mark state="warning" />
          nOS cannot show it again.
        </p>
      </div>
      <textarea
        readOnly
        aria-label={`Recovery text of ${name}`}
        className="h-48 w-full resize-none border border-rule bg-page p-3 font-mono text-xs [overflow-wrap:anywhere] whitespace-pre-wrap"
        value={text}
        onFocus={(e) => e.currentTarget.select()}
        spellCheck={false}
      />
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className="btn btn-line" onClick={download}>
          Download as a file
        </button>
        <button type="button" className="btn btn-line" onClick={copy}>
          Copy
        </button>
        <span aria-live="polite" className="text-sm">
          {copied}
        </span>
      </div>
      <p className="text-sm text-muted-foreground">
        Keep it somewhere that is not this NAS: a password manager, or on paper.
      </p>
      <label className="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          className="mt-0.5 h-4 w-4"
          checked={saved}
          onChange={(e) => setSaved(e.target.checked)}
        />
        I have saved the recovery text somewhere that is not this NAS.
      </label>
      {state.kind === 'failed' && (
        <div
          role="alert"
          className="flex items-start gap-2 border border-status-failed p-3 text-sm"
        >
          <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
          <div>
            <p>nOS did not record that it is saved, so nothing is sent there yet.</p>
            <p className="mt-1 font-mono text-muted-foreground">{state.message}</p>
          </div>
        </div>
      )}
      <div className="flex justify-end">
        <button
          type="button"
          className="btn btn-primary"
          aria-disabled={!saved || state.kind === 'saving'}
          onClick={done}
        >
          {state.kind === 'failed' ? 'Try again' : 'Done'}
        </button>
      </div>
    </div>
  )
}
