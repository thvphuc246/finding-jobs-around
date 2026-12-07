import { afterEach, describe, expect, test } from 'bun:test'
import { fetchLocations, recheckCompany } from './api'
import type { Location } from './types'

const originalFetch = globalThis.fetch

afterEach(() => {
  globalThis.fetch = originalFetch
})

const location: Location = {
  id: 2,
  companyId: 7,
  companyName: 'Company 7',
  kind: 'head_office',
  street: 'Testikatu 1',
  postalCode: '00100',
  city: 'Helsinki',
  lat: 60.17,
  lon: 24.94,
  approximate: false,
  careersUrl: 'https://example.com/careers',
  careersIsWebsite: false,
  hasFeed: false,
  status: 'hiring',
  jobs: [],
}

function stubFetch(response: () => Response) {
  globalThis.fetch = (() => Promise.resolve(response())) as unknown as typeof fetch
}

describe('fetchLocations', () => {
  test('requests the selected source', async () => {
    let requested = ''
    globalThis.fetch = ((input: string | URL | Request) => {
      requested = String(input)
      return Promise.resolve(
        new Response(JSON.stringify({ locations: [location] }), { status: 200 }),
      )
    }) as unknown as typeof fetch

    const response = await fetchLocations('thehub', new AbortController().signal)

    expect(requested).toBe('/api/locations?source=thehub')
    expect(response.locations).toEqual([location])
  })
})

describe('recheckCompany', () => {
  test('returns done with the updated locations', async () => {
    stubFetch(() => new Response(JSON.stringify({ locations: [location] }), { status: 200 }))

    expect(await recheckCompany(7)).toEqual({ kind: 'done', locations: [location] })
  })

  test('returns the cooldown from Retry-After', async () => {
    stubFetch(
      () =>
        new Response(JSON.stringify({ error: 'checked recently' }), {
          status: 429,
          headers: { 'Retry-After': '120' },
        }),
    )

    expect(await recheckCompany(7)).toEqual({ kind: 'cooldown', retryAfterSeconds: 120 })
  })

  test('returns failed for other statuses', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'boom' }), { status: 500 }))

    expect(await recheckCompany(7)).toEqual({ kind: 'failed' })
  })

  test('returns failed when fetch rejects', async () => {
    globalThis.fetch = (() => Promise.reject(new Error('offline'))) as unknown as typeof fetch

    expect(await recheckCompany(7)).toEqual({ kind: 'failed' })
  })
})
