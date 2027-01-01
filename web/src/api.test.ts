import { afterEach, describe, expect, test } from 'bun:test'
import {
  addFavourite,
  deleteAccount,
  deleteProfile,
  fetchFavourites,
  fetchLocations,
  fetchMe,
  fetchNotifications,
  fetchProfile,
  login,
  markJobsSeen,
  recheckCompany,
  removeFavourite,
  saveProfile,
  signup,
} from './api'
import type { Location, Profile } from './types'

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

const user = { username: 'alice', email: 'alice@example.com' }

describe('fetchMe', () => {
  test('returns null on 401', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'not logged in' }), { status: 401 }))

    expect(await fetchMe()).toBeNull()
  })

  test('returns the user on 200', async () => {
    stubFetch(() => new Response(JSON.stringify(user), { status: 200 }))

    expect(await fetchMe()).toEqual(user)
  })
})

describe('login', () => {
  test('returns the server error message on 401', async () => {
    stubFetch(
      () =>
        new Response(JSON.stringify({ error: 'Email/username or password is wrong' }), {
          status: 401,
        }),
    )

    expect(await login({ login: 'alice', password: 'wrong' })).toEqual({
      kind: 'error',
      message: 'Email/username or password is wrong',
    })
  })
})

describe('signup', () => {
  test('sends JSON with the content type', async () => {
    let init: RequestInit | undefined
    globalThis.fetch = ((_input: string | URL | Request, options?: RequestInit) => {
      init = options
      return Promise.resolve(new Response(JSON.stringify(user), { status: 201 }))
    }) as unknown as typeof fetch

    const result = await signup({
      username: 'alice',
      email: 'alice@example.com',
      password: 'password123',
    })

    expect(result).toEqual({ kind: 'ok', user })
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json' })
    expect(JSON.parse(String(init?.body))).toEqual({
      username: 'alice',
      email: 'alice@example.com',
      password: 'password123',
    })
  })
})

describe('deleteAccount', () => {
  test('maps 401 to wrong-password', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'password is wrong' }), { status: 401 }))

    expect(await deleteAccount('wrong')).toBe('wrong-password')
  })

  test('maps 429 to too-many-attempts', async () => {
    stubFetch(
      () => new Response(JSON.stringify({ error: 'Too many failed attempts.' }), { status: 429 }),
    )

    expect(await deleteAccount('password123')).toBe('too-many-attempts')
  })
})

describe('fetchProfile', () => {
  test('returns the profile data on 200', async () => {
    const data = {
      profile: { field: 'software', level: 'mid', skills: ['Go'] },
      skills: ['Go', 'React'],
    }
    stubFetch(() => new Response(JSON.stringify(data), { status: 200 }))

    expect(await fetchProfile(new AbortController().signal)).toEqual(data)
  })

  test('returns null on 401', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'not logged in' }), { status: 401 }))

    expect(await fetchProfile(new AbortController().signal)).toBeNull()
  })

  test('throws on 500', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'boom' }), { status: 500 }))

    expect(fetchProfile(new AbortController().signal)).rejects.toThrow()
  })
})

const profile: Profile = { field: 'software', level: 'mid', skills: ['Go'] }

describe('saveProfile', () => {
  test('sends PUT with the JSON body and returns null on 204', async () => {
    let requested = ''
    let init: RequestInit | undefined
    globalThis.fetch = ((input: string | URL | Request, options?: RequestInit) => {
      requested = String(input)
      init = options
      return Promise.resolve(new Response(null, { status: 204 }))
    }) as unknown as typeof fetch

    expect(await saveProfile(profile)).toBeNull()
    expect(requested).toBe('/api/profile')
    expect(init?.method).toBe('PUT')
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json' })
    expect(JSON.parse(String(init?.body))).toEqual(profile)
  })

  test('returns the server message on 400', async () => {
    stubFetch(
      () => new Response(JSON.stringify({ error: 'Pick at least one skill.' }), { status: 400 }),
    )

    expect(await saveProfile(profile)).toBe('Pick at least one skill.')
  })

  test('returns a generic error on a network failure', async () => {
    globalThis.fetch = (() => Promise.reject(new Error('offline'))) as unknown as typeof fetch

    expect(await saveProfile(profile)).toBe('Something went wrong. Try again.')
  })
})

describe('deleteProfile', () => {
  test('sends DELETE with an empty JSON body', async () => {
    let requested = ''
    let init: RequestInit | undefined
    globalThis.fetch = ((input: string | URL | Request, options?: RequestInit) => {
      requested = String(input)
      init = options
      return Promise.resolve(new Response(null, { status: 204 }))
    }) as unknown as typeof fetch

    expect(await deleteProfile()).toBe(true)
    expect(requested).toBe('/api/profile')
    expect(init?.method).toBe('DELETE')
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json' })
    expect(JSON.parse(String(init?.body))).toEqual({})
  })

  test('returns false on failure', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'boom' }), { status: 500 }))

    expect(await deleteProfile()).toBe(false)
  })
})

const favourite = {
  companyId: 7,
  companyName: 'Company 7',
  source: 'members' as const,
  inactive: false,
  careersUrl: 'https://example.com/careers',
  careersIsWebsite: false,
  status: 'hiring' as const,
  jobs: [],
}

describe('fetchFavourites', () => {
  test('returns null on 401', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'not logged in' }), { status: 401 }))

    expect(await fetchFavourites(new AbortController().signal)).toBeNull()
  })

  test('returns the list on 200', async () => {
    stubFetch(() => new Response(JSON.stringify({ companies: [favourite] }), { status: 200 }))

    expect(await fetchFavourites(new AbortController().signal)).toEqual([favourite])
  })
})

describe('addFavourite', () => {
  test('sends a PUT with the JSON content type', async () => {
    let requested = ''
    let init: RequestInit | undefined
    globalThis.fetch = ((input: string | URL | Request, options?: RequestInit) => {
      requested = String(input)
      init = options
      return Promise.resolve(new Response(null, { status: 204 }))
    }) as unknown as typeof fetch

    expect(await addFavourite(7)).toBe(true)
    expect(requested).toBe('/api/favourites/7')
    expect(init?.method).toBe('PUT')
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json' })
  })
})

describe('removeFavourite', () => {
  test('returns false on 500', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'boom' }), { status: 500 }))

    expect(await removeFavourite(7)).toBe(false)
  })
})

const notification = {
  jobId: 1,
  title: 'Developer',
  companyName: 'Alpha Oy',
  source: 'members' as const,
  locationId: 10,
  firstSeenAt: '2026-11-10T09:00:00Z',
  seen: false,
  url: 'https://alpha.example/jobs/1',
}

describe('fetchNotifications', () => {
  test('returns null on 401', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'not logged in' }), { status: 401 }))

    expect(await fetchNotifications(new AbortController().signal)).toBeNull()
  })

  test('returns the list on 200', async () => {
    stubFetch(
      () => new Response(JSON.stringify({ notifications: [notification] }), { status: 200 }),
    )

    expect(await fetchNotifications(new AbortController().signal)).toEqual([notification])
  })

  test('throws on 500', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'boom' }), { status: 500 }))

    expect(fetchNotifications(new AbortController().signal)).rejects.toThrow()
  })
})

describe('markJobsSeen', () => {
  test('posts the job ids', async () => {
    let requested = ''
    let init: RequestInit | undefined
    globalThis.fetch = ((input: string | URL | Request, options?: RequestInit) => {
      requested = String(input)
      init = options
      return Promise.resolve(new Response(null, { status: 204 }))
    }) as unknown as typeof fetch

    expect(await markJobsSeen([1, 2])).toBe(true)
    expect(requested).toBe('/api/notifications/seen')
    expect(init?.method).toBe('POST')
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json' })
    expect(JSON.parse(String(init?.body))).toEqual({ jobIds: [1, 2] })
  })

  test('returns false on 500', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'boom' }), { status: 500 }))

    expect(await markJobsSeen([1])).toBe(false)
  })

  test('splits 401 ids into two batches of 400 and 1', async () => {
    const requests: { url: string; method: string | undefined; jobIds: number[] }[] = []
    const ids = Array.from({ length: 401 }, (_, index) => index + 1)
    globalThis.fetch = ((input: string | URL | Request, options?: RequestInit) => {
      const body = JSON.parse(String(options?.body)) as { jobIds: number[] }
      requests.push({ url: String(input), method: options?.method, jobIds: body.jobIds })
      return Promise.resolve(new Response(null, { status: 204 }))
    }) as unknown as typeof fetch

    expect(await markJobsSeen(ids)).toBe(true)
    expect(requests).toHaveLength(2)
    expect(requests.every((request) => request.url === '/api/notifications/seen')).toBe(true)
    expect(requests.every((request) => request.method === 'POST')).toBe(true)
    expect(requests[0].jobIds).toHaveLength(400)
    expect(requests[0].jobIds[0]).toBe(1)
    expect(requests[0].jobIds[399]).toBe(400)
    expect(requests[1].jobIds).toEqual([401])
  })

  test('returns false when one batch fails', async () => {
    let call = 0
    globalThis.fetch = (() => {
      call += 1
      return Promise.resolve(new Response(null, { status: call === 1 ? 204 : 500 }))
    }) as unknown as typeof fetch
    const ids = Array.from({ length: 401 }, (_, index) => index + 1)

    expect(await markJobsSeen(ids)).toBe(false)
  })
})
