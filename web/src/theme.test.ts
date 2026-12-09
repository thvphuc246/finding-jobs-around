import { describe, expect, test } from 'bun:test'
import { parseTheme } from './theme'

describe('parseTheme', () => {
  test('keeps the light theme', () => {
    expect(parseTheme('light')).toBe('light')
  })

  test('keeps the dark theme', () => {
    expect(parseTheme('dark')).toBe('dark')
  })

  test('returns null for a missing or unknown value', () => {
    expect(parseTheme(null)).toBeNull()
    expect(parseTheme('bogus')).toBeNull()
  })
})
