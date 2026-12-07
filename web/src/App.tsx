import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { fetchLocations } from './api'
import ErrorBoundary from './ErrorBoundary'
import JobsMap from './JobsMap'
import { replaceCompany } from './locations'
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
import type { Location, Source } from './types'
import WelcomeGuide from './WelcomeGuide'

type State = { kind: 'loading' } | { kind: 'error' } | { kind: 'ready'; locations: Location[] }

export default function App() {
  const [state, setState] = useState<State>({ kind: 'loading' })
  const [source, setSource] = useState<Source>(() => parseSource(readItem('source')))
  const [consent, setConsent] = useState(readConsent)
  const controllerRef = useRef<AbortController | null>(null)

  const load = useCallback(() => {
    controllerRef.current?.abort()
    const controller = new AbortController()
    controllerRef.current = controller
    setState((prev) => (prev.kind === 'ready' ? prev : { kind: 'loading' }))
    fetchLocations(source, controller.signal)
      .then((response) => setState({ kind: 'ready', locations: response.locations }))
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return
        }
        console.error(error)
        setState({ kind: 'error' })
      })
  }, [source])

  const handleCompanyRechecked = useCallback((companyId: number, updated: Location[]) => {
    setState((prev) =>
      prev.kind === 'ready'
        ? { kind: 'ready', locations: replaceCompany(prev.locations, companyId, updated) }
        : prev,
    )
  }, [])

  const changeSource = useCallback((next: Source) => {
    writeItem('source', next)
    setSource(next)
  }, [])

  useEffect(() => {
    load()
    return () => controllerRef.current?.abort()
  }, [load])

  const choose = (choice: Consent) => {
    saveConsent(choice)
    setConsent(choice)
  }

  const changeStorageChoice = () => {
    clearConsent()
    setConsent(null)
  }

  let content: ReactNode
  if (state.kind === 'loading') {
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
          source={source}
          onSourceChange={changeSource}
          locations={state.locations}
          onCompanyRechecked={handleCompanyRechecked}
        />
      </ErrorBoundary>
    )
  }

  return (
    <>
      <header className="app-header">
        <h1 className="brand">
          <span className="brand-dot" aria-hidden="true" />
          Finding jobs around
        </h1>
      </header>
      <main className="app-main">
        {content}
        {consent === null ? <StorageConsent onChoose={choose} /> : null}
        <WelcomeGuide onChangeStorageChoice={changeStorageChoice} />
      </main>
    </>
  )
}
