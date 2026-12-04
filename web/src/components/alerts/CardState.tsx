/** A card's own loading and failure lines (F-11): one card failing does
 * not hide the others. */
import { Mark } from '@/components/ui/pixel'
import { getErrorMessage } from '@/lib/nos-client'

export function Reading({ what }: { what: string }) {
  return <p className="text-sm text-muted-foreground">Reading {what}.</p>
}

export function Unread({
  sentence,
  error,
  retry,
}: {
  sentence: string
  error: unknown
  retry: () => void
}) {
  return (
    <div role="alert" className="flex items-start gap-2 text-sm">
      <Mark state="failed" className="mt-0.5 shrink-0" />
      <div className="min-w-0">
        <p>{sentence}</p>
        <p className="mt-1 font-mono text-muted-foreground [overflow-wrap:anywhere]">
          {getErrorMessage(error)}
        </p>
        <button type="button" className="btn btn-line mt-2" onClick={retry}>
          Try again
        </button>
      </div>
    </div>
  )
}
