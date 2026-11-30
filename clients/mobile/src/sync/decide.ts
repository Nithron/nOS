// The one sync decision, ported from sync-core (engine/decide.go) and tested
// with the same vectors (clients/sync-core/engine/testdata/decisions.json).
// It compares what each side has now with what both had at the last sync.

export type SyncAction =
  | 'none' // in step, or only this side changed and its upload is queued
  | 'record' // both sides already have the same content: note it as synced
  | 'download' // the server changed, this side didn't
  | 'upload' // this side changed (or is new), the server didn't
  | 'conflict' // both changed: keep both (the server's wins the name)
  | 'delete_here' // deleted on the server, unchanged here
  | 'keep_upload' // deleted on the server but changed or new here: keep, upload again
  | 'forget'; // gone on both sides

/** Content hashes of one file; '' means absent. base*: at the last sync. */
export interface Sides {
  baseLocal: string;
  baseRemote: string;
  local: string;
  remote: string;
}

export function decide({
  baseLocal,
  baseRemote,
  local,
  remote,
}: Sides): SyncAction {
  if (local === '' && remote === '') {return 'forget';}
  if (remote === '') {
    if (baseRemote === '') {return 'upload';}
    return baseLocal !== '' && local === baseLocal
      ? 'delete_here'
      : 'keep_upload';
  }
  if (local === '') {
    return baseLocal !== '' && remote === baseRemote ? 'none' : 'download';
  }
  if (local === remote) {
    return local === baseLocal && remote === baseRemote ? 'none' : 'record';
  }
  if (baseRemote !== '' && remote === baseRemote) {return 'upload';}
  if (baseLocal !== '' && local === baseLocal) {return 'download';}
  return 'conflict';
}
