import type { Location, LocationsResponse, Source } from './types'

export type RecheckResult =
  | { kind: 'done'; locations: Location[] }
  | { kind: 'cooldown'; retryAfterSeconds: number }
  | { kind: 'failed' }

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
