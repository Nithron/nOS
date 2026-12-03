/**
 * The snapshot dialogs' choice of what to snapshot: the shares whose folder
 * is a Btrfs subvolume, from nOS (pre-v1 #95: a fixed "@", "@home", "@var",
 * "@log", which nOS refused). A saved path that is no target any more (an
 * old schedule's) is still shown, so it can be taken off.
 */
import { useQuery } from '@tanstack/react-query';
import { FailedIcon } from '@/components/icons';
import { backupApi } from '@/api/backup';
import { getErrorMessage } from '@/lib/nos-client';
import type { SnapshotTarget } from '@/api/backup.types';

interface SnapshotTargetsProps {
  selected: string[];
  onChange: (paths: string[]) => void;
  /** An error about the choice (nothing picked), shown under the list. */
  error?: string;
  /** The error's element id, for the button's aria-describedby. */
  errorId?: string;
}

export function SnapshotTargets({ selected, onChange, error, errorId }: SnapshotTargetsProps) {
  const { data, isLoading, error: loadError, refetch } = useQuery({
    queryKey: ['backup', 'targets'],
    queryFn: backupApi.targets,
  });
  const targets: SnapshotTarget[] = data ?? [];
  const stale = selected.filter((p) => !targets.some((t) => t.path === p));

  const toggle = (path: string) =>
    onChange(selected.includes(path) ? selected.filter((p) => p !== path) : [...selected, path]);

  return (
    <fieldset className="space-y-2">
      <legend className="mb-2 block text-sm font-medium">Shares</legend>
      {isLoading ? (
        <p className="text-sm text-muted-foreground">Loading the shares</p>
      ) : loadError ? (
        <div role="alert" className="flex items-start justify-between gap-4 text-sm">
          <div className="flex items-start gap-2">
            <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
            <div>
              <p>Could not load the shares that can have snapshots.</p>
              <p className="mt-1 text-muted-foreground">{getErrorMessage(loadError)}</p>
            </div>
          </div>
          <button type="button" className="btn btn-line shrink-0" onClick={() => refetch()}>
            Try again
          </button>
        </div>
      ) : (
        <>
          {targets.length === 0 && stale.length === 0 && (
            <p className="text-sm text-muted-foreground">
              No share can have snapshots: a share needs its own Btrfs subvolume, as shares made by nOS on a Btrfs
              pool have.
            </p>
          )}
          {targets.map((t) => (
            <label key={t.path} className="flex items-start gap-2">
              <input type="checkbox" className="mt-1" checked={selected.includes(t.path)} onChange={() => toggle(t.path)} />
              <span className="min-w-0">
                <span className="block">{t.name}</span>
                <span className="block break-all font-mono text-xs text-muted-foreground">{t.path}</span>
              </span>
            </label>
          ))}
          {stale.map((p) => (
            <label key={p} className="flex items-start gap-2">
              <input type="checkbox" className="mt-1" checked onChange={() => toggle(p)} />
              <span className="min-w-0">
                <span className="block break-all font-mono text-sm">{p}</span>
                <span className="block text-xs text-muted-foreground">Not a share that can have snapshots; untick it.</span>
              </span>
            </label>
          ))}
        </>
      )}
      {error && (
        <p id={errorId} role="alert" className="flex items-start gap-2 text-sm">
          <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
          {error}
        </p>
      )}
    </fieldset>
  );
}
