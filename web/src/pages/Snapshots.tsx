import { useState } from 'react';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { confirmAction } from '@/components/ui/confirm';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { formatDistanceToNow } from 'date-fns';
import { AddIcon, DeleteIcon, EmptyIcon, PoolIcon, RefreshIcon } from '@/components/icons'
import { backupApi } from '@/api/backup';
import { SnapshotTargets } from '@/components/backup/SnapshotTargets';
import { RestoreFromSnapshot } from '@/components/backup/restore/RestoreFromSnapshot';
import type { Snapshot } from '@/api/backup.types';
import { formatBytes } from '@/lib/utils';
import { toast } from '@/components/ui/toast';

export default function Snapshots() {
  const queryClient = useQueryClient();
  const [selectedSubvolume, setSelectedSubvolume] = useState<string>('');
  const [showCreateDialog, setShowCreateDialog] = useState(false);
  const [showRestoreDialog, setShowRestoreDialog] = useState(false);
  const [selectedSnapshot, setSelectedSnapshot] = useState<Snapshot | null>(null);
  
  // Fetch snapshots
  const { data: snapshotsData, isLoading } = useQuery({
    queryKey: ['snapshots', selectedSubvolume],
    queryFn: () => backupApi.snapshots.list(selectedSubvolume),
  });
  
  // Fetch stats
  // The shares' names, for the restore dialog.
  const targets = useQuery({ queryKey: ['backup-targets'], queryFn: backupApi.targets });
  const { data: stats } = useQuery({
    queryKey: ['snapshot-stats'],
    queryFn: () => backupApi.snapshots.stats(),
  });
  
  // Delete mutation
  const deleteMutation = useMutation({
    mutationFn: (id: string) => backupApi.snapshots.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['snapshots'] });
      queryClient.invalidateQueries({ queryKey: ['snapshot-stats'] });
      toast.success('Snapshot deleted successfully');
    },
    onError: () => {
      toast.error('Failed to delete snapshot');
    },
  });
  
  const snapshots = snapshotsData?.snapshots || [];
  const subvolumes = stats ? Object.keys(stats.by_subvolume) : [];
  
  const handleDelete = async (snapshot: Snapshot) => {
    if (await confirmAction({ title: 'Delete this snapshot?', description: <span className="font-mono">{snapshot.path}</span>, action: 'Delete snapshot' })) {
      deleteMutation.mutate(snapshot.id);
    }
  };
  
  const handleRestore = (snapshot: Snapshot) => {
    setSelectedSnapshot(snapshot);
    setShowRestoreDialog(true);
  };
  
  return (
    <div className="space-y-6">
      {/* Header: the button goes under the title on a narrow screen. */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="screen-title">Snapshots</h1>
          <p className="text-muted-foreground">
            Snapshots of your shares, and restoring from them
          </p>
        </div>
        <button
          onClick={() => setShowCreateDialog(true)}
          className="inline-flex shrink-0 items-center justify-center whitespace-nowrap rounded-md text-sm font-medium ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50 bg-primary text-primary-foreground hover:bg-primary/90 h-10 px-4 py-2"
        >
          <AddIcon className="w-4 h-4 mr-2" />
          Create snapshot
        </button>
      </div>
      
      {/* Stats Cards */}
      {stats && (
        <div className="grid gap-px border border-hairline bg-hairline md:grid-cols-3 [&>*]:bg-page [&>*]:p-4">
          <div>
            <p className="font-mono text-[0.8125rem] text-ink-2">Snapshots</p>
            <p className="pixel-display pixel-24 mt-2">{stats.total_count}</p>
          </div>
          <div>
            <p className="font-mono text-[0.8125rem] text-ink-2">Total size</p>
            <p className="pixel-display pixel-24 mt-2">{formatBytes(stats.total_size_bytes)}</p>
          </div>
          <div>
            <p className="font-mono text-[0.8125rem] text-ink-2">Oldest</p>
            <p className="mt-2 text-2xl">
              {stats.oldest_snapshot ? formatDistanceToNow(new Date(stats.oldest_snapshot), { addSuffix: true }) : 'None yet'}
            </p>
          </div>
        </div>
      )}
      
      {/* Subvolume Filter */}
      {subvolumes.length > 0 && (
        <div className="flex items-center space-x-4">
          <label className="text-sm font-medium">Filter by subvolume:</label>
          <select aria-label="Filter by subvolume"
            value={selectedSubvolume}
            onChange={(e) => setSelectedSubvolume(e.target.value)}
            className="field h-8 w-auto"
          >
            <option value="">All subvolumes</option>
            {subvolumes.map((subvol) => (
              <option key={subvol} value={subvol}>{subvol}</option>
            ))}
          </select>
        </div>
      )}
      
      {/* Snapshots List */}
      <div className="border border-hairline">
        {isLoading ? (
          <div className="p-8 text-center text-muted-foreground">
            Loading snapshots...
          </div>
        ) : snapshots.length === 0 ? (
          <div className="p-8 text-center">
            <EmptyIcon className="h-4 w-4 mx-auto text-muted-foreground mb-4" />
            <p className="text-muted-foreground mb-4">No snapshots found</p>
            <button
              onClick={() => setShowCreateDialog(true)}
              className="inline-flex items-center justify-center rounded-md text-sm font-medium ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50 bg-primary text-primary-foreground hover:bg-primary/90 h-10 px-4 py-2"
            >
              <AddIcon className="w-4 h-4 mr-2" />
              Create first snapshot
            </button>
          </div>
        ) : (
          <div className="divide-y">
            {snapshots.map((snapshot) => (
              <div key={snapshot.id} className="p-4 hover:bg-ink/[.09] transition-colors">
                {/* On a narrow screen the details wrap and the actions go below. */}
                <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
                  <div className="min-w-0 flex-1 basis-64">
                    <div className="flex items-center gap-3">
                      <PoolIcon className="w-5 h-5 shrink-0 text-primary" />
                      <div className="min-w-0">
                        <p className="break-all font-medium">{snapshot.path}</p>
                        <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
                          <span>Subvolume: {snapshot.subvolume}</span>
                          <span>•</span>
                          <span>
                            Created {formatDistanceToNow(new Date(snapshot.created_at), { addSuffix: true })}
                          </span>
                          {(snapshot.size_bytes ?? 0) > 0 && (
                            <>
                              <span>•</span>
                              <span>{formatBytes(snapshot.size_bytes ?? 0)}</span>
                            </>
                          )}
                          {snapshot.schedule_id && (
                            <>
                              <span>•</span>
                              <span className="text-status-ok-text">Scheduled</span>
                            </>
                          )}
                        </div>
                        {snapshot.tags && snapshot.tags.length > 0 && (
                          <div className="mt-2 flex flex-wrap items-center gap-2">
                            {snapshot.tags.map((tag: any) => (
                              <span
                                key={tag}
                                className="rounded-sm border border-rule px-2 py-0.5 text-xs text-ink"
                              >
                                {tag}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    </div>
                  </div>
                  
                  <div className="ml-8 flex shrink-0 items-center gap-2">
                    <button
                      onClick={() => handleRestore(snapshot)}
                      className="btn btn-line min-h-8 px-3"
                      title="Restore from this snapshot"
                    >
                      <RefreshIcon className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => handleDelete(snapshot)}
                      className="btn btn-line min-h-8 px-3 hover:bg-ink/[.09]"
                      title="Delete snapshot"
                      disabled={deleteMutation.isPending}
                    >
                      <DeleteIcon className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
      
      {/* Create Snapshot Dialog */}
      {showCreateDialog && (
        <CreateSnapshotDialog
          onClose={() => setShowCreateDialog(false)}
          onSuccess={() => {
            setShowCreateDialog(false);
            queryClient.invalidateQueries({ queryKey: ['snapshots'] });
            queryClient.invalidateQueries({ queryKey: ['snapshot-stats'] });
          }}
        />
      )}
      
      {/* Restore Dialog */}
      {showRestoreDialog && selectedSnapshot && (
        <RestoreFromSnapshot
          snapshot={selectedSnapshot}
          shareName={
            targets.data?.find((t) => t.path === selectedSnapshot.subvolume)?.name ??
            selectedSnapshot.subvolume.split('/').pop() ??
            selectedSnapshot.subvolume
          }
          onClose={() => {
            setShowRestoreDialog(false);
            setSelectedSnapshot(null);
          }}
        />
      )}
    </div>
  );
}

// Create Snapshot Dialog Component
function CreateSnapshotDialog({ 
  onClose, 
  onSuccess 
}: { 
  onClose: () => void;
  onSuccess: () => void;
}) {
  const [subvolumes, setSubvolumes] = useState<string[]>([]);
  const [pickError, setPickError] = useState('');
  const [tag, setTag] = useState('');
  const [isCreating, setIsCreating] = useState(false);
  
  const handleCreate = async () => {
    if (subvolumes.length === 0) {
      setPickError('Pick at least one share.');
      return;
    }
    
    setIsCreating(true);
    try {
      await backupApi.snapshots.create({ subvolumes, tag: tag || undefined });
      toast.success('Snapshot creation started');
      onSuccess();
    } catch {
      toast.error('Failed to create snapshot');
    } finally {
      setIsCreating(false);
    }
  };
  return (
    <Dialog open onOpenChange={(open) => { if (!open && !isCreating) onClose(); }}>
      <DialogContent
        className="block max-w-md"
        aria-describedby={undefined}
        // The shares load after it opens: start on the dialog, so the
        // first Tab reaches the first share, not the last field.
        onOpenAutoFocus={(e) => {
          e.preventDefault();
          (e.currentTarget as HTMLElement | null)?.focus();
        }}
      >
        <DialogTitle className="text-lg font-[560] mb-4">Create snapshot</DialogTitle>
        
        <div className="space-y-4">
          <SnapshotTargets
            selected={subvolumes}
            onChange={(paths) => {
              setSubvolumes(paths);
              if (paths.length > 0) setPickError('');
            }}
            error={pickError}
            errorId="snapshot-pick-error"
          />
          
          <div>
            <label htmlFor="tag" className="block text-sm font-medium mb-2">
              Tag (optional)
            </label>
            <input
              id="tag"
              type="text"
              value={tag}
              onChange={(e) => setTag(e.target.value)}
              placeholder="e.g., before-upgrade"
              className="field"
            />
          </div>
        </div>
        
        <div className="flex justify-end space-x-2 mt-6">
          <button
            onClick={onClose}
            className="btn"
            disabled={isCreating}
          >
            Cancel
          </button>
          <button
            onClick={handleCreate}
            className="btn btn-primary"
            disabled={isCreating}
            aria-disabled={subvolumes.length === 0}
            aria-describedby={pickError ? 'snapshot-pick-error' : undefined}
          >
            {isCreating ? 'Creating...' : 'Create snapshot'}
          </button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

