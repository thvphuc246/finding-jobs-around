import { describe, expect, test } from 'bun:test'
import { parseSource } from './source'

describe('parseSource', () => {
  test('keeps the thehub source', () => {
    expect(parseSource('thehub')).toBe('thehub')
  })

  test('keeps the members source', () => {
    expect(parseSource('members')).toBe('members')
  })

  test('defaults to members for a missing or unknown value', () => {
    expect(parseSource(null)).toBe('members')
    expect(parseSource('bogus')).toBe('members')
  })
})
