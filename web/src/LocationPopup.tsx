import type { Popup as MaplibrePopup } from 'maplibre-gl'
import { useEffect, useRef, useState } from 'react'
import { Popup } from 'react-map-gl/maplibre'
import { recheckCompany } from './api'
import { STATUS } from './geo'
import type { Location } from './types'

function XIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M18 6 6 18" />
      <path d="m6 6 12 12" />
    </svg>
  )
}

type Props = {
  location: Location
  onClose: () => void
  onFlyTo: (locationId: number) => void
  isOnMap: (locationId: number) => boolean
  onCompanyRechecked: (companyId: number, updated: Location[]) => void
  isFavourite: boolean
  onToggleFavourite: (companyId: number) => void
  hiddenJobs: number
}

type RecheckState =
  | { kind: 'idle' }
  | { kind: 'checking' }
  | { kind: 'none' }
  | { kind: 'cooldown'; minutes: number }
  | { kind: 'failed' }

export default function LocationPopup({
  location,
  onClose,
  onFlyTo,
  isOnMap,
  onCompanyRechecked,
  isFavourite,
  onToggleFavourite,
  hiddenJobs,
}: Props) {
  const [recheck, setRecheck] = useState<RecheckState>({ kind: 'idle' })
  const [leaving, setLeaving] = useState(false)
  const popupRef = useRef<MaplibrePopup>(null)

  useEffect(() => {
    if (!leaving) {
      return
    }
    const element = popupRef.current?.getElement()
    if (!element) {
      return
    }
    const handleAnimationEnd = (event: AnimationEvent) => {
      if (event.target === element) {
        onClose()
      }
    }
    element.addEventListener('animationend', handleAnimationEnd)
    return () => element.removeEventListener('animationend', handleAnimationEnd)
  }, [leaving, onClose])

  const checkForJobs = () => {
    setRecheck({ kind: 'checking' })
    void recheckCompany(location.companyId).then((result) => {
      if (result.kind === 'cooldown') {
        setRecheck({
          kind: 'cooldown',
          minutes: Math.max(1, Math.ceil(result.retryAfterSeconds / 60)),
        })
        return
      }
      if (result.kind === 'failed') {
        setRecheck({ kind: 'failed' })
        return
      }
      onCompanyRechecked(location.companyId, result.locations)
      const updated = result.locations.find((item) => item.id === location.id)
      setRecheck(!updated?.hasFeed ? { kind: 'none' } : { kind: 'idle' })
    })
  }

  return (
    <Popup
      ref={popupRef}
      longitude={location.lon}
      latitude={location.lat}
      onClose={onClose}
      closeOnClick={false}
      closeButton={false}
      className={leaving ? 'location-popup location-popup-leaving' : 'location-popup'}
      maxWidth="360px"
    >
      <div className="popup">
        <button
          type="button"
          className="popup-close"
          aria-label="Close"
          onClick={() => setLeaving(true)}
        >
          <XIcon />
        </button>
        <header className="popup-header">
          <div className="popup-meta">
            <span className="popup-kind">
              {location.kind === 'head_office' ? 'Head office' : 'Branch'}
            </span>
            <span className={`status-pill status-${location.status}`}>
              <span className="status-pill-dot" />
              {STATUS[location.status].label}
            </span>
          </div>
          <div className="popup-title">
            <h2>{location.companyName}</h2>
            <button
              type="button"
              className="favourite-toggle"
              aria-pressed={isFavourite}
              aria-label={
                isFavourite ? 'Remove Company from favourites' : 'Save Company to favourites'
              }
              onClick={() => onToggleFavourite(location.companyId)}
            >
              {isFavourite ? '★' : '☆'}
            </button>
          </div>
          {location.street !== '' ? (
            <p className="popup-address">
              {location.street}, {location.postalCode} {location.city}
              {location.approximate ? ' · Approximate location' : ''}
            </p>
          ) : null}
        </header>
        <section className="popup-jobs">
          <div className="popup-section-heading">
            <span>Open jobs</span>
            <span className="popup-count">{location.jobs.length}</span>
          </div>
          {location.jobs.length === 0 && hiddenJobs === 0 ? (
            <p className="popup-empty">No open jobs right now.</p>
          ) : null}
          {location.jobs.length > 0 ? (
            <ul className="jobs">
              {location.jobs.map((job) => {
                const showGrade =
                  job.grade !== undefined && !(job.openApplication && job.grade === null)
                return (
                  <li key={job.id} className={job.openApplication ? 'job job-open' : 'job'}>
                    <a
                      className="job-link"
                      href={job.url}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      <span className="job-copy">
                        <span className="job-title">{job.title}</span>
                        {job.isNew || job.openApplication || showGrade ? (
                          <span className="tags">
                            {job.isNew ? <span className="tag tag-new">New</span> : null}
                            {job.openApplication ? (
                              <span className="tag tag-open">Open application</span>
                            ) : null}
                            {showGrade ? (
                              <span
                                className={
                                  job.grade === null
                                    ? 'tag tag-grade-none'
                                    : `tag tag-grade-${job.grade?.toLowerCase()}`
                                }
                              >
                                {job.grade === null ? 'Not graded' : `Grade ${job.grade}`}
                              </span>
                            ) : null}
                          </span>
                        ) : null}
                      </span>
                      <span className="job-arrow" aria-hidden="true">
                        ↗
                      </span>
                    </a>
                    {job.otherPlaces.length > 0 ? (
                      <p className="places">
                        Also in:{' '}
                        {job.otherPlaces.map((place, index) => {
                          const locationId = place.locationId
                          return (
                            <span key={place.city}>
                              {index > 0 ? ', ' : ''}
                              {locationId !== null && isOnMap(locationId) ? (
                                <button type="button" onClick={() => onFlyTo(locationId)}>
                                  {place.city}
                                </button>
                              ) : (
                                place.city
                              )}
                            </span>
                          )
                        })}
                      </p>
                    ) : null}
                  </li>
                )
              })}
            </ul>
          ) : null}
          {hiddenJobs > 0 ? (
            <p className="popup-hidden">
              {hiddenJobs} other Job{hiddenJobs === 1 ? '' : 's'} hidden by your filters
            </p>
          ) : null}
        </section>
        {location.careersUrl && !location.hasFeed ? (
          <div className="popup-recheck" role="status">
            {recheck.kind === 'idle' || recheck.kind === 'checking' ? (
              <button
                type="button"
                className="button-secondary"
                onClick={checkForJobs}
                disabled={recheck.kind === 'checking'}
                aria-busy={recheck.kind === 'checking'}
              >
                {recheck.kind === 'checking' ? 'Checking…' : 'Check for jobs again'}
              </button>
            ) : null}
            {recheck.kind === 'none' ? <p>No job feed found on the careers page.</p> : null}
            {recheck.kind === 'cooldown' ? (
              <p>Checked recently. Try again in {recheck.minutes} min.</p>
            ) : null}
            {recheck.kind === 'failed' ? (
              <p>The careers page could not be checked. Try again later.</p>
            ) : null}
          </div>
        ) : null}
        {location.careersUrl ? (
          <a
            className="popup-careers"
            href={location.careersUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            Visit {location.careersIsWebsite ? 'website' : 'careers page'}{' '}
            <span aria-hidden="true">↗</span>
          </a>
        ) : (
          <p className="popup-careers popup-careers-none">No careers page known</p>
        )}
      </div>
    </Popup>
  )
}
