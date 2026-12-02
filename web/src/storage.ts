export type Consent = 'accepted' | 'rejected'

const consentKey = 'storage-consent'
const pending = new Map<string, string>()

function attempt<T>(action: () => T, fallback: T): T {
  try {
    return action()
  } catch {
    return fallback
  }
}

export function readConsent(): Consent | null {
  const value = attempt(() => localStorage.getItem(consentKey), null)
  return value === 'accepted' || value === 'rejected' ? value : null
}

export function readItem(key: string): string | null {
  return pending.get(key) ?? attempt(() => localStorage.getItem(key), null)
}

export function writeItem(key: string, value: string): void {
  const consent = readConsent()
  if (consent === 'accepted') {
    attempt(() => localStorage.setItem(key, value), undefined)
  } else if (consent === null) {
    pending.set(key, value)
  }
}

export function saveConsent(consent: Consent): void {
  attempt(() => {
    if (consent === 'rejected') {
      localStorage.clear()
    }
    localStorage.setItem(consentKey, consent)
    if (consent === 'accepted') {
      for (const [key, value] of pending) {
        localStorage.setItem(key, value)
      }
    }
  }, undefined)
  pending.clear()
}

export function clearConsent(): void {
  attempt(() => localStorage.removeItem(consentKey), undefined)
}
