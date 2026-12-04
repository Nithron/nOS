/**
 * Choose folders (pre-v1 F-13, drawn by the site session): a view in place
 * of Settings. All of a share, or only the folders chosen in its tree, read
 * from nOS one level at a time. Nested lists of tick boxes, not an ARIA
 * tree.
 */
import { useEffect, useRef, useState } from 'react';
import { BackIcon, ChevronDownIcon, ChevronRightIcon, FailedIcon, FolderIcon } from './icons';
import { errorText } from './format';
import { chosenLabel, tickState, toggle } from './folderChoice';

export interface ShareInfo {
  id: string;
  name: string;
  off: boolean;
  folders: string[];
  read_only: boolean;
}

interface FolderInfo {
  name: string;
  path: string;
}

type Level = { state: 'reading' } | { state: 'failed'; reason: string } | { state: 'read'; folders: FolderInfo[] };

function Tick({ state, label, onChange }: { state: 'ticked' | 'mixed' | 'empty'; label: string; onChange: () => void }) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current) ref.current.indeterminate = state === 'mixed';
  }, [state]);
  return (
    <input
      ref={ref}
      type="checkbox"
      aria-label={label}
      aria-checked={state === 'mixed' ? 'mixed' : state === 'ticked'}
      checked={state === 'ticked'}
      onChange={onChange}
    />
  );
}

export function FoldersView({ share, onCancel, onSaved }: { share: ShareInfo; onCancel: () => void; onSaved: (folders: string[]) => void }) {
  const [only, setOnly] = useState(share.folders.length > 0);
  const [chosen, setChosen] = useState<string[]>(share.folders);
  const [levels, setLevels] = useState<Record<string, Level>>({});
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [below, setBelow] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);

  const read = async (dir: string) => {
    setLevels((l) => ({ ...l, [dir]: { state: 'reading' } }));
    try {
      const folders = await window.go.app.App.ListFolders(share.id, dir);
      setLevels((l) => ({ ...l, [dir]: { state: 'read', folders } }));
    } catch (err) {
      setLevels((l) => ({ ...l, [dir]: { state: 'failed', reason: errorText(err, 'The server did not answer') } }));
    }
  };
  useEffect(() => {
    void read('');
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && !saving && onCancel();
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  // The rule above the footer while the tree runs under it.
  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const check = () => setBelow(el.scrollTop + el.clientHeight < el.scrollHeight - 1);
    check();
    el.addEventListener('scroll', check);
    const ro = new ResizeObserver(check);
    ro.observe(el);
    const mo = new MutationObserver(check);
    mo.observe(el, { childList: true, subtree: true });
    return () => {
      el.removeEventListener('scroll', check);
      ro.disconnect();
      mo.disconnect();
    };
  }, []);

  const childrenOf = (dir: string) => {
    const l = levels[dir];
    return l?.state === 'read' ? l.folders.map((f) => f.path) : undefined;
  };
  const root = levels[''];
  const noFolders = root?.state === 'read' && root.folders.length === 0;

  const save = async () => {
    if (saving) return;
    setSaving(true);
    setError('');
    const folders = only ? chosen : [];
    try {
      await window.go.app.App.SetShareFolders(share.id, folders);
      onSaved(folders);
    } catch (err) {
      setError(errorText(err, 'The folders could not be saved'));
      setSaving(false);
    }
  };

  const renderLevel = (dir: string, depth: number) => {
    const l = levels[dir];
    const pad = { paddingLeft: `${depth * 16}px` };
    if (!l || l.state === 'reading')
      return (
        <p className="py-2 text-xs text-ink-2" style={pad}>
          Reading {dir ? dir.split('/').pop() : share.name}
        </p>
      );
    if (l.state === 'failed')
      return (
        <div role="alert" className="flex items-start gap-2 py-2 text-xs" style={pad}>
          <FailedIcon className="mt-0.5 text-status-failed" />
          <div className="min-w-0">
            <p>Could not read this folder.</p>
            <p className="font-mono text-ink-2 [overflow-wrap:anywhere]">{l.reason}</p>
            <button type="button" className="btn btn-line mt-1" onClick={() => read(dir)}>
              Try again
            </button>
          </div>
        </div>
      );
    if (l.folders.length === 0)
      return (
        <p className="py-2 text-xs text-ink-2" style={pad}>
          No folders inside.
        </p>
      );
    return (
      <ul>
        {l.folders.map((f) => {
          const state = tickState(chosen, f.path);
          const isOpen = !!open[f.path];
          return (
            <li key={f.path}>
              <div className="flex h-8 items-center gap-2" style={pad}>
                <button
                  type="button"
                  className="grid h-6 w-6 place-content-center text-ink-2 hover:text-ink"
                  aria-label={`Show the folders in ${f.name}`}
                  aria-expanded={isOpen}
                  onClick={() => {
                    setOpen((o) => ({ ...o, [f.path]: !isOpen }));
                    if (!isOpen && !levels[f.path]) void read(f.path);
                  }}
                >
                  {isOpen ? <ChevronDownIcon /> : <ChevronRightIcon />}
                </button>
                <Tick state={state} label={f.name} onChange={() => setChosen((c) => toggle(c, f.path, childrenOf))} />
                <FolderIcon className="shrink-0" />
                <span className="min-w-0 truncate" title={f.path}>
                  {f.name}
                </span>
                {state === 'mixed' && <span className="shrink-0 text-xs text-ink-2">only the chosen folders inside</span>}
              </div>
              {isOpen && renderLevel(f.path, depth + 1)}
            </li>
          );
        })}
      </ul>
    );
  };

  return (
    <main className="flex h-full flex-col">
      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto p-6">
        <button type="button" className="inline-flex items-center gap-1 text-ink-2 hover:text-ink" onClick={() => !saving && onCancel()}>
          <BackIcon />
          Settings
        </button>
        <h1 className="screen-title mt-2">{share.name}: folders</h1>

        {root?.state === 'failed' ? (
          <div role="alert" className="mt-4 flex items-start gap-2">
            <FailedIcon className="mt-0.5 text-status-failed" />
            <div className="min-w-0">
              <p>The folders of {share.name} could not be read.</p>
              <p className="font-mono text-xs text-ink-2 [overflow-wrap:anywhere]">{root.reason}</p>
              <button type="button" className="btn btn-line mt-2" onClick={() => read('')}>
                Try again
              </button>
              {share.folders.length > 0 && (
                <div className="mt-3">
                  <p className="text-xs text-ink-2">Chosen now:</p>
                  <ul className="font-mono text-xs">
                    {share.folders.map((f) => (
                      <li key={f}>{f}</li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          </div>
        ) : null}

        {noFolders ? (
          <p className="mt-4">This share has no folders. Its files sync as they are.</p>
        ) : (
          <fieldset className="mt-4">
            <legend className="sr-only">What syncs</legend>
            <div className="divide-y divide-hairline border-y border-hairline">
              {[
                { value: false, name: `Sync all of ${share.name}`, line: 'Every folder, now and later.' },
                { value: true, name: 'Sync only the folders I choose', line: 'Files at the top of the share always sync.' },
              ].map((o) => (
                <label
                  key={String(o.value)}
                  className={`relative flex cursor-pointer items-start gap-3 py-3 pl-3 ${only === o.value ? 'before:absolute before:inset-y-1 before:left-0 before:w-[2px] before:bg-ink' : ''}`}
                >
                  <input type="radio" name="folders-mode" className="mt-0.5" checked={only === o.value} onChange={() => setOnly(o.value)} disabled={o.value && root?.state !== 'read'} />
                  <span>
                    <span className="block">{o.name}</span>
                    <span className="block text-xs text-ink-2">{o.line}</span>
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        )}

        {only && !noFolders && root?.state !== 'failed' && <div className="mt-3">{renderLevel('', 0)}</div>}
      </div>

      {/* A share with no folders has nothing to save: no footer. */}
      {!noFolders && (
        <div className={`space-y-3 px-6 pb-6 ${below ? 'border-t border-hairline pt-3' : ''}`}>
          <div className="space-y-1 text-xs text-ink-2">
            <p>Folders left out stay on this computer and on the server. Nothing is deleted.</p>
            <p>A folder chosen again is compared with the server, as on the first sync.</p>
          </div>
          {error && (
            <p role="alert" className="flex items-start gap-2 text-sm">
              <FailedIcon className="mt-0.5 text-status-failed" />
              {error}
            </p>
          )}
          <div className="flex items-center justify-between gap-3">
            <span className="text-sm" aria-live="polite">
              {!only ? 'All folders' : chosen.length === 0 ? `No folder chosen. Choose one, or sync all of ${share.name}.` : chosenLabel(chosen.length)}
            </span>
            <div className="flex gap-2">
              <button type="button" className="btn btn-line" disabled={saving} onClick={onCancel}>
                Cancel
              </button>
              <button type="button" className="btn btn-primary" aria-disabled={saving || (only && chosen.length === 0)} onClick={() => !(only && chosen.length === 0) && save()}>
                {saving ? 'Saving' : 'Save'}
              </button>
            </div>
          </div>
        </div>
      )}
    </main>
  );
}
