import { describe, expect, test } from 'bun:test'
import { parseRoute, routePath } from './route'

describe('parseRoute', () => {
  test('reads the favourites path', () => {
    expect(parseRoute('/favourites')).toBe('favourites')
  })

  test('treats every other path as the map', () => {
    expect(parseRoute('/')).toBe('map')
    expect(parseRoute('/anything')).toBe('map')
  })
})

describe('routePath', () => {
  test('builds the path for each route', () => {
    expect(routePath('map')).toBe('/')
    expect(routePath('favourites')).toBe('/favourites')
  })
})
