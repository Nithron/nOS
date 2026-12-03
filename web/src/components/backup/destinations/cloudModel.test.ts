import { describe, expect, it } from 'vitest'
import {
  cloudRequest,
  cloudWhere,
  failureLine,
  initialValues,
  problems,
  recoveryFileName,
  recoveryUnconfirmed,
  shownFields,
} from './cloudModel'
import type { Destination } from '@/api/backup.types'

const dest = (over: Partial<Destination>): Destination => ({
  id: 'd1',
  name: 'Office cloud',
  type: 'rclone',
  enabled: true,
  created_at: '',
  updated_at: '',
  ...over,
})

describe('the cloud form', () => {
  it('asks Amazon S3 for no endpoint, the others for one', () => {
    expect(shownFields('s3', { provider: 'AWS' }).map((f) => f.key)).not.toContain('endpoint')
    expect(shownFields('s3', { provider: 'Wasabi' }).map((f) => f.key)).toContain('endpoint')
  })

  it('needs every field but the folder in a bucket, and a region only for Amazon', () => {
    const v = {
      ...initialValues('s3'),
      access_key_id: 'AKIA',
      secret_access_key: 'x',
      bucket: 'family-backups',
    }
    expect(problems('s3', v)).toEqual({ region: 'Region is needed.' })
    expect(problems('s3', { ...v, region: 'eu-central-1' })).toEqual({})
    expect(problems('s3', { ...v, provider: 'Minio', endpoint: 'http://minio.lan:9000' })).toEqual(
      {},
    )
    expect(Object.keys(problems('sftp', initialValues('sftp'))).sort()).toEqual([
      'folder',
      'host',
      'pass',
      'user',
    ])
  })

  it('refuses a path that climbs out, a bad port, an address without a scheme', () => {
    expect(
      problems('b2', { account: 'a', key: 'k', bucket: 'b', folder: '../x' }).folder,
    ).toBeTruthy()
    expect(
      problems('sftp', { host: 'h', user: 'u', pass: 'p', folder: '/b', port: '70000' }).port,
    ).toBeTruthy()
    expect(
      problems('webdav', {
        url: 'dav.example.com',
        vendor: 'other',
        user: 'u',
        pass: 'p',
        folder: 'nos',
      }).url,
    ).toBeTruthy()
  })

  it('sends the parameters of the fields shown, and the bucket and folder as the path', () => {
    const req = cloudRequest(' Office cloud ', 's3', {
      provider: 'AWS',
      endpoint: 'https://left.over',
      region: '',
      access_key_id: 'AKIA',
      secret_access_key: 'sec',
      bucket: 'family-backups',
      folder: '/nos/',
    })
    expect(req).toEqual({
      name: 'Office cloud',
      type: 'rclone',
      enabled: true,
      backend: 's3',
      remote_path: 'family-backups/nos',
      params: { provider: 'AWS', access_key_id: 'AKIA', secret_access_key: 'sec' },
    })
    expect(
      cloudRequest('x', 'sftp', {
        host: 'h',
        port: '22',
        user: 'u',
        pass: 'p',
        folder: '/backups/nos',
      }).remote_path,
    ).toBe('/backups/nos')
  })
})

describe('after adding', () => {
  it('names the recovery file after the destination and the day', () => {
    expect(recoveryFileName('Office cloud (R2)', new Date('2026-12-03T21:40:00Z'))).toBe(
      'nos-recovery-office-cloud-r2-2026-12-03.txt',
    )
    expect(recoveryFileName('...', new Date('2026-12-03T00:00:00Z'))).toBe(
      'nos-recovery-destination-2026-12-03.txt',
    )
  })

  it('says which failure it was when nosd could tell', () => {
    expect(failureLine('destination.credentials')).toBe('The credentials were refused.')
    expect(failureLine('destination.unreachable')).toBe('The endpoint did not answer.')
    expect(failureLine('destination.failed')).toBeNull()
  })

  it('shows where without a secret, the provider after it', () => {
    expect(
      cloudWhere(
        dest({ backend: 's3', remote_path: 'family-backups/nos', provider: 'Cloudflare' }),
      ),
    ).toEqual({
      where: 's3:family-backups/nos',
      provider: 'Cloudflare R2',
    })
    expect(
      cloudWhere(dest({ backend: 'sftp', host: 'files.example.com', remote_path: '/backups' }))
        .where,
    ).toBe('sftp:files.example.com:/backups')
  })

  it('knows a cloud destination whose recovery text was never confirmed', () => {
    expect(recoveryUnconfirmed(dest({}))).toBe(true)
    expect(recoveryUnconfirmed(dest({ recovery_confirmed: true }))).toBe(false)
    expect(recoveryUnconfirmed(dest({ type: 'ssh' }))).toBe(false)
  })
})
