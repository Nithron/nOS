/**
 * With the native offline sync (Android), the pairing lives in its mockStore:
 * an older pairing moves there from the keychain, and a 401 is refreshed
 * through it (shared with the background jobs).
 */
import * as Keychain from 'react-native-keychain';
import type {Credentials} from '../src/api/credentials';

const mockStore: {creds: Credentials | null} = {creds: null};
const mockRefreshAfter = jest.fn<Promise<Credentials | null>, [string]>();

jest.mock('react-native', () => ({
  NativeModules: {
    NosSync: {
      loadCredentials: jest.fn(async () => mockStore.creds),
      saveCredentials: jest.fn(async (c: Credentials) => {
        mockStore.creds = c;
      }),
      clearCredentials: jest.fn(async () => {
        mockStore.creds = null;
      }),
      refreshAfter: (t: string) => mockRefreshAfter(t),
    },
  },
  Platform: {OS: 'android'},
}));
jest.mock('../src/native/pinning', () => ({
  setServerPin: jest.fn(async () => undefined),
  clearServerPins: jest.fn(async () => undefined),
}));

import {loadCredentials} from '../src/api/credentials';
import {NosClient, SessionEndedError} from '../src/api/client';

const OLD: Credentials = {
  serverUrl: 'https://nas.local:8443',
  deviceToken: 'nos_dt_old',
  refreshToken: 'nos_rt_old',
  serverKey: 'ab'.repeat(32),
};

function reply(status: number, body: unknown = {}) {
  const text = JSON.stringify(body);
  return {
    status,
    ok: status < 300,
    text: async () => text,
    json: async () => body,
  } as unknown as Response;
}

beforeEach(() => {
  mockStore.creds = null;
  mockRefreshAfter.mockReset();
});

it('moves a pairing from the keychain to the native mockStore', async () => {
  await Keychain.setGenericPassword('nos-device', JSON.stringify(OLD), {
    service: 'com.nithron.sync.pairing',
  });
  expect(await loadCredentials()).toEqual(OLD);
  expect(mockStore.creds).toEqual(OLD);
  expect(
    await Keychain.getGenericPassword({service: 'com.nithron.sync.pairing'}),
  ).toBe(false);
  expect(await loadCredentials()).toEqual(OLD);
});

it('refreshes a refused token through the native mockStore', async () => {
  mockStore.creds = OLD;
  mockRefreshAfter.mockImplementation(async () => {
    mockStore.creds = {
      ...OLD,
      deviceToken: 'nos_dt_new',
      refreshToken: 'nos_rt_new',
    };
    return mockStore.creds;
  });
  const auth: string[] = [];
  const fetchFn = jest.fn(async (_url: unknown, init?: RequestInit) => {
    const a = (init?.headers as Record<string, string>).Authorization;
    auth.push(a);
    return a === 'Bearer nos_dt_new'
      ? reply(200, {device_id: 'd'})
      : reply(401);
  });
  const client = new NosClient(fetchFn as unknown as typeof fetch);
  expect(await client.restore()).toBe(true);
  await client.getConfig();
  expect(mockRefreshAfter).toHaveBeenCalledWith('nos_dt_old');
  expect(auth).toEqual(['Bearer nos_dt_old', 'Bearer nos_dt_new']);
});

it('ends the session when the native mockStore says the pairing is over', async () => {
  mockStore.creds = OLD;
  mockRefreshAfter.mockResolvedValue(null);
  const client = new NosClient((async () =>
    reply(401)) as unknown as typeof fetch);
  const ended = jest.fn();
  client.onSessionEnded = ended;
  await client.restore();
  await expect(client.getConfig()).rejects.toBeInstanceOf(SessionEndedError);
  expect(ended).toHaveBeenCalled();
  expect(mockStore.creds).toBeNull();
});
