import { afterEach, beforeEach, describe, expect, test } from 'bun:test'
import { clearConsent, readConsent, readItem, saveConsent, writeItem } from './storage'

function installStorage(): Map<string, string> {
  const values = new Map<string, string>()
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => {
        values.set(key, value)
      },
      removeItem: (key: string) => {
        values.delete(key)
      },
      clear: () => {
        values.clear()
      },
    },
  })
  return values
}

function blockStorage(): void {
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    get() {
      throw new DOMException('Access is denied', 'SecurityError')
    },
  })
}

beforeEach(() => {
  installStorage()
  saveConsent('rejected')
})

afterEach(() => {
  Reflect.deleteProperty(globalThis, 'localStorage')
})

describe('storage', () => {
  test('blocked storage throws nowhere', () => {
    blockStorage()

    expect(readItem('map-view')).toBeNull()
    expect(readConsent()).toBeNull()
    expect(() => writeItem('map-view', '{}')).not.toThrow()
    expect(() => saveConsent('accepted')).not.toThrow()
  })

  test('writes are held until Accept', () => {
    const values = installStorage()

    writeItem('welcome-dismissed', 'true')
    expect(values.has('welcome-dismissed')).toBe(false)
    expect(readItem('welcome-dismissed')).toBe('true')

    saveConsent('accepted')
    expect(values.get('welcome-dismissed')).toBe('true')
    expect(readConsent()).toBe('accepted')
  })

  test('Reject deletes saved and held values', () => {
    const values = installStorage()
    values.set('map-view', '{"longitude":24.94,"latitude":60.17,"zoom":10}')
    writeItem('welcome-dismissed', 'true')

    saveConsent('rejected')
    writeItem('map-view', '{"longitude":24.94,"latitude":60.17,"zoom":11}')

    expect(values.has('map-view')).toBe(false)
    expect(values.has('welcome-dismissed')).toBe(false)
    expect([...values.entries()]).toEqual([['storage-consent', 'rejected']])
  })

  test('changing the choice asks again', () => {
    installStorage()
    saveConsent('accepted')
    expect(readConsent()).toBe('accepted')

    clearConsent()
    expect(readConsent()).toBeNull()
  })
})
