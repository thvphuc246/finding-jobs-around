import type {
  FavouriteCompany,
  JobNotification,
  Location,
  LocationsResponse,
  Profile,
  ProfileData,
  Source,
  User,
} from './types'

export type RecheckResult =
  | { kind: 'done'; locations: Location[] }
  | { kind: 'cooldown'; retryAfterSeconds: number }
  | { kind: 'failed' }

export type AuthResult = { kind: 'ok'; user: User } | { kind: 'error'; message: string }

const jsonHeaders = { 'Content-Type': 'application/json' }
const genericError = 'Something went wrong. Try again.'

export async function fetchLocations(
  source: Source,
  signal: AbortSignal,
): Promise<LocationsResponse> {
  const response = await fetch(`/api/locations?source=${source}`, { signal })
  if (!response.ok) {
    throw new Error(`Failed to load locations (HTTP ${response.status})`)
  }
  return (await response.json()) as LocationsResponse
}

export async function recheckCompany(companyId: number): Promise<RecheckResult> {
  try {
    const response = await fetch(`/api/companies/${companyId}/recheck`, { method: 'POST' })
    if (response.ok) {
      const body = (await response.json()) as LocationsResponse
      return { kind: 'done', locations: body.locations }
    }
    if (response.status === 429) {
      const retryAfter = Number(response.headers.get('Retry-After'))
      return {
        kind: 'cooldown',
        retryAfterSeconds: Number.isFinite(retryAfter) && retryAfter > 0 ? retryAfter : 3600,
      }
    }
    return { kind: 'failed' }
  } catch {
    return { kind: 'failed' }
  }
}

export async function fetchMe(): Promise<User | null> {
  const response = await fetch('/api/auth/me')
  if (response.status === 401) {
    return null
  }
  if (!response.ok) {
    throw new Error(`Failed to load account (HTTP ${response.status})`)
  }
  return (await response.json()) as User
}

export function login(input: { login: string; password: string }): Promise<AuthResult> {
  return postAuth('/api/auth/login', input)
}

export function signup(input: {
  username: string
  email: string
  password: string
}): Promise<AuthResult> {
  return postAuth('/api/auth/signup', input)
}

export async function logout(): Promise<void> {
  try {
    await fetch('/api/auth/logout', {
      method: 'POST',
      headers: jsonHeaders,
      body: JSON.stringify({}),
    })
  } catch {
    return
  }
}

export async function deleteAccount(
  password: string,
): Promise<'ok' | 'wrong-password' | 'too-many-attempts' | 'failed'> {
  try {
    const response = await fetch('/api/auth/me', {
      method: 'DELETE',
      headers: jsonHeaders,
      body: JSON.stringify({ password }),
    })
    if (response.ok) {
      return 'ok'
    }
    if (response.status === 401) {
      return 'wrong-password'
    }
    if (response.status === 429) {
      return 'too-many-attempts'
    }
    return 'failed'
  } catch {
    return 'failed'
  }
}

export async function fetchProfile(signal: AbortSignal): Promise<ProfileData | null> {
  const response = await fetch('/api/profile', { signal })
  if (response.status === 401) {
    return null
  }
  if (!response.ok) {
    throw new Error(`Failed to load profile (HTTP ${response.status})`)
  }
  return (await response.json()) as ProfileData
}

export async function saveProfile(profile: Profile): Promise<string | null> {
  try {
    const response = await fetch('/api/profile', {
      method: 'PUT',
      headers: jsonHeaders,
      body: JSON.stringify(profile),
    })
    if (response.ok) {
      return null
    }
    if (response.status === 400) {
      return (await errorMessage(response)) ?? genericError
    }
    return genericError
  } catch {
    return genericError
  }
}

export async function deleteProfile(): Promise<boolean> {
  try {
    const response = await fetch('/api/profile', {
      method: 'DELETE',
      headers: jsonHeaders,
      body: JSON.stringify({}),
    })
    return response.ok
  } catch {
    return false
  }
}

export async function fetchFavourites(signal: AbortSignal): Promise<FavouriteCompany[] | null> {
  const response = await fetch('/api/favourites', { signal })
  if (response.status === 401) {
    return null
  }
  if (!response.ok) {
    throw new Error(`Failed to load favourites (HTTP ${response.status})`)
  }
  const body = (await response.json()) as { companies: FavouriteCompany[] }
  return body.companies
}

export function addFavourite(companyId: number): Promise<boolean> {
  return sendFavourite('PUT', companyId)
}

export function removeFavourite(companyId: number): Promise<boolean> {
  return sendFavourite('DELETE', companyId)
}

export async function fetchNotifications(signal: AbortSignal): Promise<JobNotification[] | null> {
  const response = await fetch('/api/notifications', { signal })
  if (response.status === 401) {
    return null
  }
  if (!response.ok) {
    throw new Error(`Failed to load notifications (HTTP ${response.status})`)
  }
  const body = (await response.json()) as { notifications: JobNotification[] }
  return body.notifications
}

const SEEN_BATCH_SIZE = 400

export async function markJobsSeen(jobIds: number[]): Promise<boolean> {
  const batches: Promise<boolean>[] = []
  for (let start = 0; start < jobIds.length; start += SEEN_BATCH_SIZE) {
    batches.push(postSeenJobs(jobIds.slice(start, start + SEEN_BATCH_SIZE)))
  }
  return (await Promise.all(batches)).every(Boolean)
}

async function postSeenJobs(jobIds: number[]): Promise<boolean> {
  try {
    const response = await fetch('/api/notifications/seen', {
      method: 'POST',
      headers: jsonHeaders,
      body: JSON.stringify({ jobIds }),
    })
    return response.ok
  } catch {
    return false
  }
}

async function sendFavourite(method: 'PUT' | 'DELETE', companyId: number): Promise<boolean> {
  try {
    const response = await fetch(`/api/favourites/${companyId}`, {
      method,
      headers: jsonHeaders,
      body: JSON.stringify({}),
    })
    return response.ok
  } catch {
    return false
  }
}

async function postAuth(path: string, input: unknown): Promise<AuthResult> {
  try {
    const response = await fetch(path, {
      method: 'POST',
      headers: jsonHeaders,
      body: JSON.stringify(input),
    })
    if (response.ok) {
      return { kind: 'ok', user: (await response.json()) as User }
    }
    return { kind: 'error', message: (await errorMessage(response)) ?? genericError }
  } catch {
    return { kind: 'error', message: genericError }
  }
}

async function errorMessage(response: Response): Promise<string | null> {
  try {
    const body = (await response.json()) as { error?: unknown }
    return typeof body.error === 'string' ? body.error : null
  } catch {
    return null
  }
}
