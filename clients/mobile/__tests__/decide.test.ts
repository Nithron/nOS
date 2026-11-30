import * as fs from 'fs';
import * as path from 'path';
import {decide, type SyncAction} from '../src/sync/decide';

interface Vector {
  name: string;
  base_local: string;
  base_remote: string;
  local: string;
  remote: string;
  want: SyncAction;
}

// The same file sync-core's engine tests (TestDecideVectors).
const file = path.resolve(
  __dirname,
  '../../sync-core/engine/testdata/decisions.json',
);
const {cases} = JSON.parse(fs.readFileSync(file, 'utf8')) as {cases: Vector[]};

describe('sync decisions (shared with sync-core)', () => {
  it('has the shared vectors', () => {
    expect(cases.length).toBeGreaterThanOrEqual(10);
  });
  it.each(cases.map(c => [c.name, c] as const))('%s', (_name, c) => {
    expect(
      decide({
        baseLocal: c.base_local,
        baseRemote: c.base_remote,
        local: c.local,
        remote: c.remote,
      }),
    ).toBe(c.want);
  });
});
