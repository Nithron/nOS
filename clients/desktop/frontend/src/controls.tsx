import { BackIcon } from './icons';

/**
 * Back to the main screen: the arrow with its word, as on the phone app
 * (an icon never stands without its word in navigation), on the screen's
 * left edge above the title.
 */
export function BackButton({ onBack }: { onBack: () => void }) {
  return (
    <button
      type="button"
      onClick={onBack}
      className="inline-flex min-h-8 items-center gap-2 rounded-control text-ink-2 hover:text-ink focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
    >
      <BackIcon />
      Back
    </button>
  );
}

/**
 * Why something failed: a plain sentence first, then the raw error in the
 * mono face, quieter. Without a sentence, the raw error alone.
 */
export function FailureText({ reason, raw }: { reason?: string; raw: string }) {
  return (
    <div className="pl-6 text-xs">
      {reason && <p>{reason}</p>}
      {raw && <p className="break-words font-mono text-ink-2">{raw}</p>}
    </div>
  );
}
