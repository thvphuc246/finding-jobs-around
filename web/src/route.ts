export type Route = 'map' | 'favourites'

export function parseRoute(pathname: string): Route {
  return pathname === '/favourites' ? 'favourites' : 'map'
}

export function routePath(route: Route): string {
  return route === 'favourites' ? '/favourites' : '/'
}
