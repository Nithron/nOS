/**
 * What needs the user (pre-v1 #79: the app showed no errors or conflicts):
 * files that didn't sync after their retries, and conflicts. Nothing here
 * erases a file: a conflict's two versions are both on disk, and the user
 * keeps or deletes one in the folder.
 */
import { useState } from 'react';
import { BackIcon, FailedIcon, FolderIcon, RefreshIcon, StatusMark } from './icons';
import { count, errorText, formatTime } from './format';

export interface FailedFile {
  id: number;
  share_id: string;
  share_name: string;
  path: string;
  operation: string;
  error: string;
}

export interface OpenConflict {
  id: number;
  share_id: string;
  share_name: string;
  path: string;
  kind: string;
  copy_path: string;
  when: string;
}

export interface Problems {
  failed: FailedFile[];
  conflicts: OpenConflict[];
}

export const noProblems: Problems = { failed: [], conflicts: [] };

export function hasProblems(p: Problems): boolean {
  return p.failed.length > 0 || p.conflicts.length > 0;
}

function summary(p: Problems): string {
  const parts: string[] = [];
  if (p.failed.length) parts.push(`${count(p.failed.length, 'file', 'files')} did not sync`);
  if (p.conflicts.length) parts.push(count(p.conflicts.length, 'conflict', 'conflicts'));
  return parts.join(', ');
}

/** The main screen's line when something needs the user. */
export function ProblemsRow({ problems, readError, onReview }: { problems: Problems; readError: string; onReview: () => void }) {
  if (readError) {
    return (
      <p role="alert" className="mt-6 flex items-start gap-2 border-y border-hairline py-3">
        <FailedIcon className="mt-0.5 text-status-failed" />
        {readError}
      </p>
    );
  }
  if (!hasProblems(problems)) return null;
  return (
    <section aria-label="Needs attention" className="mt-6 flex items-center justify-between gap-4 border-y border-hairline py-3">
      <StatusMark state={problems.failed.length ? 'failed' : 'warning'}>{summary(problems)}</StatusMark>
      <button type="button" onClick={onReview} className="btn btn-line btn-compact shrink-0">
        Review
      </button>
    </section>
  );
}

function baseName(path: string): string {
  return path.split('/').pop() || path;
}

function conflictWords(c: OpenConflict): { title: string; detail: string } {
  const changed = 'Changed here and on nOS';
  switch (c.kind) {
    case 'both_kept':
      return { title: changed, detail: `Both versions are kept: this computer's as ${baseName(c.copy_path)}, the one from nOS under its own name.` };
    case 'not_resolved':
      return { title: changed, detail: "This computer's version could not be moved aside, so the one from nOS was not downloaded over it. Nothing was changed." };
    case 'kept_local':
      return { title: changed, detail: "This computer's version replaced the one on nOS." };
    case 'kept_remote':
      return { title: changed, detail: "The version from nOS replaced this computer's." };
    case 'case_clash':
      return {
        title: 'Names differ only in capitals',
        detail: `nOS has ${baseName(c.path)}, and this folder has a file whose name differs only in capitals. This computer cannot hold both, so that one stays on nOS.`,
      };
    default:
      return { title: changed, detail: 'Compare the versions in the folder.' };
  }
}

function failedWord(op: string): string {
  switch (op) {
    case 'upload':
      return 'Upload failed';
    case 'download':
      return 'Download failed';
    case 'delete_remote':
      return 'Delete on nOS failed';
    default:
      return 'Did not sync';
  }
}

type Act = (key: string, what: () => Promise<void>, failed: string) => void;

function ConflictRow({ c, busy, act }: { c: OpenConflict; busy: string; act: Act }) {
  const { title, detail } = conflictWords(c);
  const pathId = `conflict-${c.id}-path`;
  const app = window.go.app.App;
  return (
    <li className="py-3">
      <div className="flex items-center justify-between gap-3">
        <StatusMark state="warning">{title}</StatusMark>
        <time dateTime={c.when} className="shrink-0 font-mono text-xs text-ink-2 tabular-nums">
          {formatTime(c.when)}
        </time>
      </div>
      <p id={pathId} className="mt-1 truncate pl-6 font-mono text-xs" title={`${c.share_name}/${c.path}`}>
        {c.share_name}/{c.path}
      </p>
      <p className="pl-6 text-xs text-ink-2">{detail}</p>
      <div className="mt-2 flex flex-wrap gap-2 pl-6">
        <button
          type="button"
          aria-describedby={pathId}
          disabled={busy !== ''}
          onClick={() => act(`show-${c.id}`, () => app.ShowInFolder(c.share_id, c.path), 'Could not open the folder')}
          className="btn btn-line btn-compact"
        >
          <FolderIcon />
          Show in folder
        </button>
        <button
          type="button"
          aria-describedby={pathId}
          disabled={busy !== ''}
          onClick={() => act(`dismiss-${c.id}`, () => app.DismissConflict(c.id), 'Could not dismiss it')}
          className="btn btn-line btn-compact"
        >
          {busy === `dismiss-${c.id}` ? 'Dismissing' : 'Dismiss'}
        </button>
      </div>
    </li>
  );
}

function FailedRow({ f, busy, act }: { f: FailedFile; busy: string; act: Act }) {
  const pathId = `failed-${f.id}-path`;
  return (
    <li className="py-3">
      <StatusMark state="failed">{failedWord(f.operation)}</StatusMark>
      <p id={pathId} className="mt-1 truncate pl-6 font-mono text-xs" title={`${f.share_name}/${f.path}`}>
        {f.share_name}/{f.path}
      </p>
      {f.error && <p className="break-words pl-6 text-xs text-ink-2">{f.error}</p>}
      <div className="mt-2 pl-6">
        <button
          type="button"
          aria-describedby={pathId}
          disabled={busy !== ''}
          onClick={() => act(`retry-${f.id}`, () => window.go.app.App.RetryFailed(f.id), 'Could not retry it')}
          className="btn btn-line btn-compact"
        >
          <RefreshIcon />
          {busy === `retry-${f.id}` ? 'Retrying' : 'Retry'}
        </button>
      </div>
    </li>
  );
}

export function ProblemsView({ problems, onBack, onChange }: { problems: Problems; onBack: () => void; onChange: () => void }) {
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');

  const act: Act = async (key, what, failed) => {
    setBusy(key);
    setError('');
    try {
      await what();
      onChange();
    } catch (err) {
      setError(`${failed}: ${errorText(err, 'no reason given')}`);
    } finally {
      setBusy('');
    }
  };

  return (
    <main className="p-6">
      <div className="flex items-center gap-2">
        <button type="button" onClick={onBack} className="icon-btn" aria-label="Back">
          <BackIcon />
        </button>
        <h1 className="screen-title">Needs attention</h1>
      </div>

      {error && (
        <p role="alert" className="mt-4 flex items-start gap-2">
          <FailedIcon className="mt-0.5 text-status-failed" />
          {error}
        </p>
      )}

      {!hasProblems(problems) && (
        <div className="mt-8">
          <p className="pixel-display pixel-24">Nothing needs attention</p>
          <p className="mt-2 text-ink-2">Files that do not sync, and files changed here and on nOS at once, show here.</p>
        </div>
      )}

      {problems.conflicts.length > 0 && (
        <section className="mt-6" aria-labelledby="conflicts-title">
          <h2 id="conflicts-title" className="label mb-2">
            Conflicts
          </h2>
          <ul className="divide-y divide-hairline border-y border-hairline">
            {problems.conflicts.map((c) => (
              <ConflictRow key={c.id} c={c} busy={busy} act={act} />
            ))}
          </ul>
        </section>
      )}

      {problems.failed.length > 0 && (
        <section className="mt-8" aria-labelledby="failed-title">
          <div className="mb-2 flex items-center justify-between gap-4">
            <h2 id="failed-title" className="label">
              Did not sync
            </h2>
            <button
              type="button"
              disabled={busy !== ''}
              onClick={() => act('retry-all', () => window.go.app.App.RetryAllFailed(), 'Could not retry them')}
              className="btn btn-line btn-compact"
            >
              <RefreshIcon />
              {busy === 'retry-all' ? 'Retrying' : 'Retry all'}
            </button>
          </div>
          <ul className="divide-y divide-hairline border-y border-hairline">
            {problems.failed.map((f) => (
              <FailedRow key={f.id} f={f} busy={busy} act={act} />
            ))}
          </ul>
        </section>
      )}
    </main>
  );
}
