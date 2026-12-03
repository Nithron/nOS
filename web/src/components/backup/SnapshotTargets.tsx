/**
 * The snapshot dialogs' choice of what to snapshot: the shares whose folder
 * is a Btrfs subvolume, from nOS (pre-v1 #95: a fixed "@", "@home", "@var",
 * "@log", which nOS refused). A saved path that is no target any more (an
 * old schedule's) is still shown, so it can be taken off.
 */
import { useQuery } from '@tanstack/react-query';
import { FailedIcon } from '@/components/icons';
import { backupApi } from '@/api/backup';
import type { SnapshotTarget } from '@/api/backup.types';

interface SnapshotTargetsProps {
  selected: string[];
  onChange: (paths: string[]) => void;
}

export function SnapshotTargets({ selected, onChange }: SnapshotTargetsProps) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['backup', 'targets'],
    queryFn: backupApi.targets,
  });
  const targets: SnapshotTarget[] = data ?? [];
  const stale = selected.filter((p) => !targets.some((t) => t.path === p));

  const toggle = (path: string) =>
    onChange(selected.includes(path) ? selected.filter((p) => p !== path) : [...selected, path]);

  if (isLoading) return <p className="text-sm text-muted-foreground">Loading the shares</p>;
  if (error) {
    return (
      <p role="alert" className="flex items-start gap-2 text-sm">
        <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
        Could not load the shares that can have snapshots.
      </p>
    );
  }
  return (
    <fieldset className="space-y-2">
      <legend className="mb-2 block text-sm font-medium">Shares</legend>
      {targets.length === 0 && stale.length === 0 && (
        <p className="text-sm text-muted-foreground">
          No share can have snapshots: a share needs its own Btrfs subvolume, as shares made by nOS on a Btrfs pool
          have.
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
    </fieldset>
  );
}
