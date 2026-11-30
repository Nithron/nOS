/**
 * Where the pairing is kept: the device and refresh tokens are the
 * device's credentials, so they live in the platform's secure store
 * (Android Keystore, iOS Keychain) through react-native-keychain, not in
 * AsyncStorage.
 */

import * as Keychain from 'react-native-keychain';
import {nativeSync} from '../native/sync';

export interface Credentials {
  serverUrl: string;
  deviceToken: string;
  refreshToken: string | null;
  /** The pinned server key (SHA-256 of its TLS public key, hex) */
  serverKey: string | null;
}

const SERVICE = 'com.nithron.sync.pairing';
const ACCOUNT = 'nos-device';

/**
 * Where the native offline sync is built (Android), it keeps the one copy
 * of the pairing, so the app and the background jobs never use tokens the
 * other has already refreshed away. A pairing from before is moved there.
 */
export async function loadCredentials(): Promise<Credentials | null> {
  if (nativeSync) {
    const saved = asCredentials(await nativeSync.loadCredentials());
    if (saved) {
      return saved;
    }
    const old = await loadFromKeychain();
    if (old) {
      await nativeSync.saveCredentials(old);
      await Keychain.resetGenericPassword({service: SERVICE});
    }
    return old;
  }
  return loadFromKeychain();
}

async function loadFromKeychain(): Promise<Credentials | null> {
  const entry = await Keychain.getGenericPassword({service: SERVICE});
  if (!entry) {
    return null;
  }
  return decodeCredentials(entry.password);
}

export async function saveCredentials(credentials: Credentials): Promise<void> {
  if (nativeSync) {
    return nativeSync.saveCredentials(credentials);
  }
  const saved = await Keychain.setGenericPassword(
    ACCOUNT,
    JSON.stringify(credentials),
    {
      service: SERVICE,
      accessible: Keychain.ACCESSIBLE.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY,
    },
  );
  if (!saved) {
    throw new Error("The pairing couldn't be saved on this device");
  }
}

export async function clearCredentials(): Promise<void> {
  if (nativeSync) {
    // The pins, their copies and camera upload go with the pairing.
    await nativeSync.clearCredentials();
  }
  await Keychain.resetGenericPassword({service: SERVICE});
}

/** null when what's stored isn't a pairing (an older or damaged entry). */
export function decodeCredentials(raw: string): Credentials | null {
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return null;
  }
  return asCredentials(value);
}

/** The pairing in value, or null when it isn't one. */
export function asCredentials(value: unknown): Credentials | null {
  if (typeof value !== 'object' || value === null) {
    return null;
  }
  const v = value as Record<string, unknown>;
  if (typeof v.serverUrl !== 'string' || typeof v.deviceToken !== 'string') {
    return null;
  }
  return {
    serverUrl: v.serverUrl,
    deviceToken: v.deviceToken,
    refreshToken: typeof v.refreshToken === 'string' ? v.refreshToken : null,
    serverKey: typeof v.serverKey === 'string' ? v.serverKey : null,
  };
}
