import { useState } from 'react';
import { readNumber, scheduleNumbersError, shown } from './backupScheduleNumbers';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Switch } from '@/components/ui/switch';
import { confirmAction } from '@/components/ui/confirm';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { formatDistanceToNow } from 'date-fns';
import { AddIcon, DeleteIcon, EditIcon, ScheduleIcon, StartIcon, TimeIcon, WarningIcon } from '@/components/icons'
import { backupApi } from '@/api/backup';
import { SendToField } from '@/components/backup/SendToField';
import type { Destination } from '@/api/backup.types';
import { SnapshotTargets } from '@/components/backup/SnapshotTargets';
import type { Schedule, ScheduleFrequency, RetentionPolicy } from '@/api/backup.types';
import { toast } from '@/components/ui/toast';

export default function BackupSchedules() {
  const queryClient = useQueryClient();
  const [showCreateDialog, setShowCreateDialog] = useState(false);
  const [editingSchedule, setEditingSchedule] = useState<Schedule | null>(null);
  const destinations = useQuery({ queryKey: ['backup-destinations'], queryFn: backupApi.destinations.list });
  
  // Fetch schedules
  const { data, isLoading } = useQuery({
    queryKey: ['backup-schedules'],
    queryFn: () => backupApi.schedules.list(),
  });
  
  // Toggle enabled mutation
  const toggleMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      backupApi.schedules.update(id, { enabled }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['backup-schedules'] });
      toast.success('Schedule updated');
    },
    onError: () => {
      toast.error('Failed to update schedule');
    },
  });
  
  // Delete mutation
  const deleteMutation = useMutation({
    mutationFn: (id: string) => backupApi.schedules.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['backup-schedules'] });
      toast.success('Schedule deleted');
    },
    onError: () => {
      toast.error('Failed to delete schedule');
    },
  });
  
  const schedules = data?.schedules || [];
  
  const handleToggle = (schedule: Schedule) => {
    toggleMutation.mutate({ id: schedule.id, enabled: !schedule.enabled });
  };
  
  const handleDelete = async (schedule: Schedule) => {
    if (await confirmAction({ title: `Delete the schedule ${schedule.name}?`, description: 'Snapshots it already made are kept.', action: 'Delete schedule' })) {
      deleteMutation.mutate(schedule.id);
    }
  };
  
  const handleRunNow = async (schedule: Schedule) => {
    try {
      await backupApi.snapshots.create({ 
        subvolumes: schedule.subvolumes,
        tag: `manual-${schedule.name}`
      });
      toast.success('Backup started');
    } catch {
      toast.error('Failed to start backup');
    }
  };
  
  const formatFrequency = (freq: ScheduleFrequency) => {
    switch (freq.type) {
      case 'hourly':
        return `Every hour at :${String(freq.minute || 0).padStart(2, '0')}`;
      case 'daily':
        return `Daily at ${String(freq.hour || 0).padStart(2, '0')}:${String(freq.minute || 0).padStart(2, '0')}`;
      case 'weekly': {
        const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
        return `Weekly on ${days[freq.weekday || 0]} at ${String(freq.hour || 0).padStart(2, '0')}:${String(freq.minute || 0).padStart(2, '0')}`;
      }
      case 'monthly':
        return `Monthly on day ${freq.day || 1} at ${String(freq.hour || 0).padStart(2, '0')}:${String(freq.minute || 0).padStart(2, '0')}`;
      case 'cron':
        return `Cron: ${freq.cron}`;
      default:
        return 'Unknown';
    }
  };
  
  const formatRetention = (retention: RetentionPolicy) => {
    const parts = [];
    if (retention.days > 0) parts.push(`${retention.days} daily`);
    if (retention.weeks > 0) parts.push(`${retention.weeks} weekly`);
    if (retention.months > 0) parts.push(`${retention.months} monthly`);
    if (retention.years > 0) parts.push(`${retention.years} yearly`);
    if (parts.length === 0 && retention.min_keep > 0) {
      parts.push(`Keep minimum ${retention.min_keep}`);
    }
    return parts.join(', ') || 'No retention';
  };
  
  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="screen-title">Backup schedules</h1>
          <p className="text-muted-foreground">
            Configure automatic backup schedules with retention policies
          </p>
        </div>
        <button
          onClick={() => setShowCreateDialog(true)}
          className="inline-flex items-center justify-center rounded-md text-sm font-medium ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50 bg-primary text-primary-foreground hover:bg-primary/90 h-10 px-4 py-2"
        >
          <AddIcon className="w-4 h-4 mr-2" />
          Create schedule
        </button>
      </div>
      
      {/* Schedules List */}
      <div className="border border-hairline">
        {isLoading ? (
          <div className="p-8 text-center text-muted-foreground">
            Loading schedules...
          </div>
        ) : schedules.length === 0 ? (
          <div className="p-8 text-center">
            <ScheduleIcon className="w-12 h-12 mx-auto text-muted-foreground mb-4" />
            <p className="text-muted-foreground mb-4">No backup schedules configured</p>
            <button
              onClick={() => setShowCreateDialog(true)}
              className="inline-flex items-center justify-center rounded-md text-sm font-medium ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50 bg-primary text-primary-foreground hover:bg-primary/90 h-10 px-4 py-2"
            >
              <AddIcon className="w-4 h-4 mr-2" />
              Create first schedule
            </button>
          </div>
        ) : (
          <div className="divide-y">
            {schedules.map((schedule: any) => (
              <div key={schedule.id} className="p-4">
                <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center space-x-3">
                      <Switch
                        aria-label={`Schedule ${schedule.name}`}
                        checked={schedule.enabled}
                        onCheckedChange={() => handleToggle(schedule)}
                        disabled={toggleMutation.isPending}
                      />
                      <div>
                        <p className="font-medium">{schedule.name}</p>
                        <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
                          <span className="flex items-center">
                            <TimeIcon className="w-3 h-3 mr-1" />
                            {formatFrequency(schedule.frequency)}
                          </span>
                          <span>•</span>
                          <span>Subvolumes: {schedule.subvolumes.join(', ')}</span>
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
                          <span>Retention: {formatRetention(schedule.retention)}</span>
                          {schedule.destination_id && (
                            <SendsTo id={schedule.destination_id} destinations={destinations.data?.destinations} />
                          )}
                        </div>
                        <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
                          {schedule.last_run && (
                            <span className="text-muted-foreground">
                              Last run: {formatDistanceToNow(new Date(schedule.last_run), { addSuffix: true })}
                            </span>
                          )}
                          {schedule.next_run && schedule.enabled && (
                            <span className="text-status-ok-text">
                              Next run: {formatDistanceToNow(new Date(schedule.next_run), { addSuffix: true })}
                            </span>
                          )}
                        </div>
                      </div>
                    </div>
                  </div>
                  
                  <div className="flex items-center space-x-2">
                    <button
                      onClick={() => handleRunNow(schedule)}
                      className="btn btn-line min-h-8 px-3"
                    >
                      <StartIcon className="h-4 w-4" />
                      Run now
                    </button>
                    <button
                      onClick={() => setEditingSchedule(schedule)}
                      className="btn btn-line min-h-8 px-3"
                      title="Edit schedule"
                    >
                      <EditIcon className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => handleDelete(schedule)}
                      className="btn btn-line min-h-8 px-3 hover:bg-ink/[.09]"
                      title="Delete schedule"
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
      
      {/* Create/Edit Dialog */}
      {(showCreateDialog || editingSchedule) && (
        <ScheduleDialog
          schedule={editingSchedule}
          onClose={() => {
            setShowCreateDialog(false);
            setEditingSchedule(null);
          }}
          onSuccess={() => {
            setShowCreateDialog(false);
            setEditingSchedule(null);
            queryClient.invalidateQueries({ queryKey: ['backup-schedules'] });
          }}
        />
      )}
    </div>
  );
}

// Schedule Dialog Component
function ScheduleDialog({ 
  schedule, 
  onClose, 
  onSuccess 
}: { 
  schedule?: Schedule | null;
  onClose: () => void;
  onSuccess: () => void;
}) {
  const [name, setName] = useState(schedule?.name || '');
  const [enabled, setEnabled] = useState(schedule?.enabled ?? true);
  const [subvolumes, setSubvolumes] = useState<string[]>(schedule?.subvolumes || []);
  const [pickError, setPickError] = useState('');
  const [frequencyType, setFrequencyType] = useState(schedule?.frequency.type || 'daily');
  const [frequency, setFrequency] = useState<ScheduleFrequency>(schedule?.frequency || {
    type: 'daily',
    hour: 2,
    minute: 0,
  });
  const [retention, setRetention] = useState<RetentionPolicy>(schedule?.retention || {
    min_keep: 3,
    days: 7,
    weeks: 4,
    months: 6,
    years: 1,
  });
  const [isSaving, setIsSaving] = useState(false);
  const [destinationId, setDestinationId] = useState(schedule?.destination_id || '');
  const destinations = useQuery({ queryKey: ['backup-destinations'], queryFn: backupApi.destinations.list });
  const destList = destinations.data?.destinations ?? [];
  const destRemoved = !!destinationId && destinations.isSuccess && !destList.some((d) => d.id === destinationId);
  
  const handleSave = async () => {
    if (!name) {
      toast.error('Schedule name is required');
      return;
    }
    
    if (subvolumes.length === 0) {
      setPickError('Pick at least one share.');
      return;
    }

    const numbers = scheduleNumbersError(frequency, retention);
    if (numbers) {
      toast.error(numbers);
      return;
    }
    
    setIsSaving(true);
    try {
      const data = {
        name,
        enabled,
        subvolumes,
        frequency,
        retention,
        destination_id: destRemoved ? '' : destinationId,
        pre_hooks: [],
        post_hooks: [],
      };
      
      if (schedule) {
        await backupApi.schedules.update(schedule.id, data);
        toast.success('Schedule updated');
      } else {
        await backupApi.schedules.create(data);
        toast.success('Schedule created');
      }
      onSuccess();
    } catch {
      toast.error(schedule ? 'Failed to update schedule' : 'Failed to create schedule');
    } finally {
      setIsSaving(false);
    }
  };
  
  
  return (
    <Dialog open onOpenChange={(open) => { if (!open && !isSaving) onClose(); }}>
      <DialogContent className="block max-w-2xl max-h-[80vh] overflow-y-auto" aria-describedby={undefined}>
        <DialogTitle className="text-lg font-[560] mb-4">
          {schedule ? 'Edit schedule' : 'Create backup schedule'}
        </DialogTitle>
        
        <div className="space-y-4">
          {/* Basic Settings */}
          <div>
            <label htmlFor="name" className="block text-sm font-medium mb-2">
              Schedule name
            </label>
            <input
              id="name"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g., Nightly Documents"
              className="field"
            />
          </div>
          
          <div className="flex items-center">
            <input
              id="enabled"
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
              className="mr-2"
            />
            <label htmlFor="enabled" className="text-sm">
              Enable schedule immediately
            </label>
          </div>
          
          {/* What to snapshot */}
          <SnapshotTargets
            selected={subvolumes}
            onChange={(paths) => {
              setSubvolumes(paths);
              if (paths.length > 0) setPickError('');
            }}
            error={pickError}
            errorId="schedule-pick-error"
          />
          
          {/* Frequency */}
          <div>
            <label className="block text-sm font-medium mb-2">
              Frequency
            </label>
            <select aria-label="Frequency"
              value={frequencyType}
              onChange={(e) => {
                const type = e.target.value as any;
                setFrequencyType(type);
                setFrequency({ ...frequency, type });
              }}
              className="field mb-2"
            >
              <option value="hourly">Hourly</option>
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
              <option value="monthly">Monthly</option>
              <option value="cron">Custom (Cron)</option>
            </select>
            
            {frequencyType === 'hourly' && (
              <div>
                <label className="mb-1 block text-sm">Minute of hour (0-59)</label>
                <input aria-label="Minute of the hour"
                  type="number"
                  min="0"
                  max="59"
                  value={shown(frequency.minute)}
                  onChange={(e) => setFrequency({ ...frequency, minute: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
            )}
            
            {(frequencyType === 'daily' || frequencyType === 'weekly' || frequencyType === 'monthly') && (
              <div className="flex items-center space-x-4">
                <div>
                  <label className="mb-1 block text-sm">Hour (0-23)</label>
                  <input aria-label="Hour"
                    type="number"
                    min="0"
                    max="23"
                    value={shown(frequency.hour)}
                    onChange={(e) => setFrequency({ ...frequency, hour: readNumber(e.target.value) })}
                    className="field h-8 w-20"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-sm">Minute (0-59)</label>
                  <input aria-label="Minute"
                    type="number"
                    min="0"
                    max="59"
                    value={shown(frequency.minute)}
                    onChange={(e) => setFrequency({ ...frequency, minute: readNumber(e.target.value) })}
                    className="field h-8 w-20"
                  />
                </div>
              </div>
            )}
            
            {frequencyType === 'weekly' && (
              <div className="mt-2">
                <label className="mb-1 block text-sm">Day of week</label>
                <select aria-label="Day of the week"
                  value={shown(frequency.weekday)}
                  onChange={(e) => setFrequency({ ...frequency, weekday: readNumber(e.target.value) })}
                  className="field h-8 w-auto"
                >
                  <option value="0">Sunday</option>
                  <option value="1">Monday</option>
                  <option value="2">Tuesday</option>
                  <option value="3">Wednesday</option>
                  <option value="4">Thursday</option>
                  <option value="5">Friday</option>
                  <option value="6">Saturday</option>
                </select>
              </div>
            )}
            
            {frequencyType === 'monthly' && (
              <div className="mt-2">
                <label className="mb-1 block text-sm">Day of month (1-31)</label>
                <input aria-label="Day of the month"
                  type="number"
                  min="1"
                  max="31"
                  value={shown(frequency.day)}
                  onChange={(e) => setFrequency({ ...frequency, day: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
            )}
            
            {frequencyType === 'cron' && (
              <div className="mt-2">
                <input aria-label="Cron expression"
                  type="text"
                  value={frequency.cron || ''}
                  onChange={(e) => setFrequency({ ...frequency, cron: e.target.value })}
                  placeholder="0 2 * * *"
                  className="field"
                />
                <p className="text-xs text-muted-foreground mt-1">
                  Standard cron expression (minute hour day month weekday)
                </p>
              </div>
            )}
          </div>
          
          <SendToField value={destinationId} onChange={setDestinationId} destinations={destList} removed={destRemoved} />

          {/* Retention */}
          <div>
            <p className="text-sm font-[560]">Snapshots to keep</p>
            <p className="mb-2 text-sm text-ink-2">
              The newest snapshot of each day, week, month and year is kept, as many as set here, and never fewer than the minimum.
            </p>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1 block text-sm">At least</label>
                <input aria-label="Keep at least"
                  type="number"
                  min="0"
                  value={shown(retention.min_keep)}
                  onChange={(e) => setRetention({ ...retention, min_keep: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
              <div>
                <label className="mb-1 block text-sm">Daily</label>
                <input aria-label="Daily snapshots to keep"
                  type="number"
                  min="0"
                  value={shown(retention.days)}
                  onChange={(e) => setRetention({ ...retention, days: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
              <div>
                <label className="mb-1 block text-sm">Weekly</label>
                <input aria-label="Weekly snapshots to keep"
                  type="number"
                  min="0"
                  value={shown(retention.weeks)}
                  onChange={(e) => setRetention({ ...retention, weeks: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
              <div>
                <label className="mb-1 block text-sm">Monthly</label>
                <input aria-label="Monthly snapshots to keep"
                  type="number"
                  min="0"
                  value={shown(retention.months)}
                  onChange={(e) => setRetention({ ...retention, months: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
              <div>
                <label className="mb-1 block text-sm">Yearly</label>
                <input aria-label="Yearly snapshots to keep"
                  type="number"
                  min="0"
                  value={shown(retention.years)}
                  onChange={(e) => setRetention({ ...retention, years: readNumber(e.target.value) })}
                  className="field h-8 w-20"
                />
              </div>
            </div>
            <p className="text-xs text-muted-foreground mt-2">
              Grandfather-Father-Son retention: keeps daily, weekly, monthly, and yearly snapshots
            </p>
          </div>
        </div>
        
        <div className="flex justify-end space-x-2 mt-6">
          <button
            onClick={onClose}
            className="btn"
            disabled={isSaving}
          >
            Cancel
          </button>
          <button
            onClick={handleSave}
            className="btn btn-primary"
            disabled={isSaving}
            aria-disabled={subvolumes.length === 0}
            aria-describedby={pickError ? 'schedule-pick-error' : undefined}
          >
            {isSaving ? 'Saving...' : (schedule ? 'Update schedule' : 'Create schedule')}
          </button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

/** A schedule's destination in its row (F-10). */
function SendsTo({ id, destinations }: { id: string; destinations?: Destination[] }) {
  if (!destinations) return null;
  const d = destinations.find((x) => x.id === id);
  if (!d) {
    return (
      <span className="inline-flex items-center gap-1 text-ink">
        <WarningIcon className="h-3 w-3 text-status-warning" />
        Sends to a destination that was removed
      </span>
    );
  }
  return <span>Sends to {d.name}</span>;
}
