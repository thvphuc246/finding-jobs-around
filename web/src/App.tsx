import {
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react'
import AccountMenu from './AccountMenu'
import AuthDialog from './AuthDialog'
import {
  addFavourite,
  fetchFavourites,
  fetchLocations,
  fetchMe,
  fetchNotifications,
  fetchProfile,
  markJobsSeen,
  removeFavourite,
} from './api'
import BrandMark from './BrandMark'
import ErrorBoundary from './ErrorBoundary'
import FavouritesPage from './FavouritesPage'
import { withGrades } from './grade'
import JobsMap from './JobsMap'
import { replaceCompany } from './locations'
import NotificationsMenu from './NotificationsMenu'
import { markSeen, unseenJobIdsAt } from './notifications'
import ProfileDialog, { type ProfileState } from './ProfileDialog'
import { parseRoute, type Route, routePath } from './route'
import StorageConsent from './StorageConsent'
import { parseSource } from './source'
import {
  type Consent,
  clearConsent,
  readConsent,
  readItem,
  saveConsent,
  writeItem,
} from './storage'
import ThemeToggle from './ThemeToggle'
import { parseTheme, subscribeToSystemTheme, systemTheme, type Theme } from './theme'
import type {
  Auth,
  FavouriteCompany,
  JobNotification,
  Location,
  Profile,
  Source,
  User,
} from './types'
import WelcomeGuide from './WelcomeGuide'

type State =
  | { kind: 'loading' }
  | { kind: 'error' }
  | { kind: 'ready'; source: Source; locations: Location[] }

export default function App() {
  const [state, setState] = useState<State>({ kind: 'loading' })
  const [source, setSource] = useState<Source>(() => parseSource(readItem('source')))
  const [chosenTheme, setChosenTheme] = useState<Theme | null>(() => parseTheme(readItem('theme')))
  const osTheme = useSyncExternalStore(subscribeToSystemTheme, systemTheme)
  const theme = chosenTheme ?? osTheme
  const [consent, setConsent] = useState(readConsent)
  const [auth, setAuth] = useState<Auth>({ kind: 'loading' })
  const [authDialogOpen, setAuthDialogOpen] = useState(false)
  const [profileState, setProfileState] = useState<ProfileState>({ kind: 'loading' })
  const [profileDialogOpen, setProfileDialogOpen] = useState(false)
  const [route, setRoute] = useState<Route>(() => parseRoute(location.pathname))
  const [favourites, setFavourites] = useState<FavouriteCompany[] | null>(null)
  const [notifications, setNotifications] = useState<JobNotification[] | null>(null)
  const [focus, setFocus] = useState<{ source: Source; locationId: number } | null>(null)
  const controllerRef = useRef<AbortController | null>(null)
  const favouritesControllerRef = useRef<AbortController | null>(null)
  const notificationsControllerRef = useRef<AbortController | null>(null)
  const profileControllerRef = useRef<AbortController | null>(null)
  const pendingFavouriteRef = useRef<number | null>(null)

  const load = useCallback(() => {
    controllerRef.current?.abort()
    const controller = new AbortController()
    controllerRef.current = controller
    setState((prev) => (prev.kind === 'ready' ? prev : { kind: 'loading' }))
    fetchLocations(source, controller.signal)
      .then((response) => setState({ kind: 'ready', source, locations: response.locations }))
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return
        }
        console.error(error)
        setState({ kind: 'error' })
      })
  }, [source])

  const loadFavourites = useCallback(() => {
    favouritesControllerRef.current?.abort()
    const controller = new AbortController()
    favouritesControllerRef.current = controller
    setFavourites(null)
    fetchFavourites(controller.signal)
      .then((list) => {
        if (!controller.signal.aborted) {
          setFavourites(list ?? [])
        }
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return
        }
        console.error(error)
        setFavourites([])
      })
  }, [])

  const loadNotifications = useCallback(() => {
    notificationsControllerRef.current?.abort()
    const controller = new AbortController()
    notificationsControllerRef.current = controller
    fetchNotifications(controller.signal)
      .then((list) => {
        if (!controller.signal.aborted) {
          setNotifications(list)
        }
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return
        }
        console.error(error)
        setNotifications(null)
      })
  }, [])

  const loadProfile = useCallback(() => {
    profileControllerRef.current?.abort()
    const controller = new AbortController()
    profileControllerRef.current = controller
    setProfileState({ kind: 'loading' })
    fetchProfile(controller.signal)
      .then((data) => {
        if (controller.signal.aborted) {
          return
        }
        if (data === null) {
          setProfileState({ kind: 'error' })
          return
        }
        setProfileState({ kind: 'ready', data })
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return
        }
        console.error(error)
        setProfileState({ kind: 'error' })
      })
  }, [])

  const handleCompanyRechecked = useCallback((companyId: number, updated: Location[]) => {
    setState((prev) =>
      prev.kind === 'ready'
        ? {
            kind: 'ready',
            source: prev.source,
            locations: replaceCompany(prev.locations, companyId, updated),
          }
        : prev,
    )
  }, [])

  const changeSource = useCallback((next: Source) => {
    writeItem('source', next)
    setSource(next)
  }, [])

  const openNotification = useCallback(
    (notification: JobNotification) => {
      if (notification.source !== source) {
        changeSource(notification.source)
      }
      setFocus({ source: notification.source, locationId: notification.locationId })
    },
    [changeSource, source],
  )

  const clearFocus = useCallback(() => setFocus(null), [])

  const markLocationSeen = useCallback(
    (location: Location) => {
      if (auth.kind !== 'user' || notifications === null) {
        return
      }
      const ids = unseenJobIdsAt(location, notifications)
      if (ids.length === 0) {
        return
      }
      setNotifications((current) => current && markSeen(current, new Set(ids)))
      void markJobsSeen(ids)
    },
    [auth.kind, notifications],
  )

  const markAllSeen = useCallback(() => {
    if (notifications === null) {
      return
    }
    const ids = notifications
      .filter((notification) => !notification.seen)
      .map((notification) => notification.jobId)
    if (ids.length === 0) {
      return
    }
    setNotifications((current) => current && markSeen(current, new Set(ids)))
    void markJobsSeen(ids)
  }, [notifications])

  const toggleTheme = useCallback(() => {
    const next = theme === 'dark' ? 'light' : 'dark'
    writeItem('theme', next)
    setChosenTheme(next)
  }, [theme])

  const navigate = useCallback((next: Route) => {
    history.pushState(null, '', routePath(next))
    setRoute(next)
  }, [])

  const showMap = useCallback(() => navigate('map'), [navigate])
  const showFavourites = useCallback(() => navigate('favourites'), [navigate])

  useLayoutEffect(() => {
    document.documentElement.dataset.theme = theme
  }, [theme])

  useEffect(() => {
    load()
    return () => controllerRef.current?.abort()
  }, [load])

  useEffect(() => {
    const handlePopState = () => setRoute(parseRoute(location.pathname))
    window.addEventListener('popstate', handlePopState)
    return () => window.removeEventListener('popstate', handlePopState)
  }, [])

  useEffect(() => {
    let cancelled = false
    fetchMe()
      .then((user) => {
        if (!cancelled) {
          setAuth(user === null ? { kind: 'anonymous' } : { kind: 'user', user })
        }
      })
      .catch((error: unknown) => {
        console.error(error)
        if (!cancelled) {
          setAuth({ kind: 'anonymous' })
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    if (auth.kind !== 'user') {
      setFavourites(null)
      return
    }
    loadFavourites()
    return () => favouritesControllerRef.current?.abort()
  }, [auth.kind, loadFavourites])

  useEffect(() => {
    if (auth.kind !== 'user') {
      setNotifications(null)
      return
    }
    loadNotifications()
    return () => notificationsControllerRef.current?.abort()
  }, [auth.kind, loadNotifications])

  useEffect(() => {
    if (auth.kind !== 'user') {
      profileControllerRef.current?.abort()
      profileControllerRef.current = null
      setProfileState({ kind: 'loading' })
      return
    }
    loadProfile()
    return () => profileControllerRef.current?.abort()
  }, [auth.kind, loadProfile])

  const openAuth = useCallback(() => setAuthDialogOpen(true), [])
  const closeAuth = useCallback(() => {
    pendingFavouriteRef.current = null
    setAuthDialogOpen(false)
  }, [])

  const handleAuthenticated = useCallback(
    (user: User) => {
      setAuth({ kind: 'user', user })
      setAuthDialogOpen(false)
      const pending = pendingFavouriteRef.current
      if (pending === null) {
        return
      }
      pendingFavouriteRef.current = null
      void addFavourite(pending).then(() => loadFavourites())
    },
    [loadFavourites],
  )

  const handleLoggedOut = useCallback(() => {
    setProfileDialogOpen(false)
    setAuth({ kind: 'anonymous' })
  }, [])

  const closeProfile = useCallback(() => setProfileDialogOpen(false), [])
  const showProfile = useCallback(() => setProfileDialogOpen(true), [])

  const handleProfileSaved = useCallback((profile: Profile) => {
    setProfileState((current) =>
      current.kind === 'ready' ? { kind: 'ready', data: { ...current.data, profile } } : current,
    )
    setProfileDialogOpen(false)
  }, [])

  const handleProfileRemoved = useCallback(() => {
    setProfileState((current) =>
      current.kind === 'ready'
        ? { kind: 'ready', data: { ...current.data, profile: null } }
        : current,
    )
    setProfileDialogOpen(false)
  }, [])

  const profile =
    auth.kind === 'user' && profileState.kind === 'ready' ? profileState.data.profile : null

  const gradedLocations = useMemo(
    () => (state.kind === 'ready' ? withGrades(state.locations, profile) : []),
    [state, profile],
  )
  const gradedFavourites = useMemo(
    () => (favourites ? withGrades(favourites, profile) : null),
    [favourites, profile],
  )

  const favouriteIds = useMemo(
    () => new Set((favourites ?? []).map((company) => company.companyId)),
    [favourites],
  )

  const toggleFavourite = useCallback(
    (companyId: number) => {
      if (auth.kind !== 'user') {
        pendingFavouriteRef.current = companyId
        setAuthDialogOpen(true)
        return
      }
      const saved = favourites?.some((company) => company.companyId === companyId) ?? false
      if (saved) {
        void removeFavourite(companyId).then((ok) => {
          if (ok) {
            setFavourites((current) =>
              current === null
                ? current
                : current.filter((company) => company.companyId !== companyId),
            )
          }
        })
        return
      }
      void addFavourite(companyId).then((ok) => {
        if (ok) {
          loadFavourites()
        }
      })
    },
    [auth.kind, favourites, loadFavourites],
  )

  const choose = (choice: Consent) => {
    saveConsent(choice)
    setConsent(choice)
  }

  const changeStorageChoice = () => {
    clearConsent()
    setConsent(null)
  }

  let content: ReactNode
  if (route === 'favourites') {
    content = (
      <FavouritesPage
        auth={auth}
        favourites={gradedFavourites}
        onLogin={openAuth}
        onRemove={toggleFavourite}
        onShowMap={showMap}
      />
    )
  } else if (state.kind === 'loading') {
    content = (
      <div className="status" role="status">
        <div className="spinner" />
        <p>Loading map and locations…</p>
      </div>
    )
  } else if (state.kind === 'error') {
    content = (
      <div className="status" role="alert">
        <p className="status-error">The locations could not be loaded.</p>
        <button type="button" className="button-primary" onClick={load}>
          Retry
        </button>
      </div>
    )
  } else {
    content = (
      <ErrorBoundary>
        <JobsMap
          theme={theme}
          source={source}
          onSourceChange={changeSource}
          locations={gradedLocations}
          hasProfile={profile !== null}
          onCompanyRechecked={handleCompanyRechecked}
          favouriteIds={favouriteIds}
          onToggleFavourite={toggleFavourite}
          focusLocationId={
            focus !== null && focus.source === state.source ? focus.locationId : null
          }
          onFocusDone={clearFocus}
          onLocationOpened={markLocationSeen}
        />
      </ErrorBoundary>
    )
  }

  return (
    <>
      <header className="app-header">
        <h1 className="brand">
          <a
            className="brand-link"
            href="/"
            onClick={(event) => {
              event.preventDefault()
              navigate('map')
            }}
          >
            <span className="brand-symbol">
              <BrandMark size={28} />
            </span>
            <span>
              jobs<span className="brand-light">around</span>
              <span className="brand-dot">.</span>
            </span>
          </a>
        </h1>
        <div className="header-actions">
          <ThemeToggle theme={theme} onToggle={toggleTheme} />
          {route === 'map' && auth.kind === 'user' && notifications !== null ? (
            <NotificationsMenu
              notifications={notifications}
              onOpen={openNotification}
              onMarkAllSeen={markAllSeen}
            />
          ) : null}
          <AccountMenu
            auth={auth}
            onOpenAuth={openAuth}
            onLoggedOut={handleLoggedOut}
            onShowFavourites={showFavourites}
            onShowProfile={showProfile}
          />
        </div>
      </header>
      <main className="app-main">
        {content}
        <StorageConsent hidden={consent !== null} onChoose={choose} />
        <WelcomeGuide onChangeStorageChoice={changeStorageChoice} />
        <AuthDialog
          open={authDialogOpen}
          onClose={closeAuth}
          onAuthenticated={handleAuthenticated}
        />
        <ProfileDialog
          open={profileDialogOpen}
          profileState={profileState}
          onClose={closeProfile}
          onRetry={loadProfile}
          onSaved={handleProfileSaved}
          onRemoved={handleProfileRemoved}
        />
      </main>
    </>
  )
}
