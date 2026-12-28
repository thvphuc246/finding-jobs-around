import { STATUS } from './geo'
import { SOURCE_LABEL } from './source'
import type { Auth, FavouriteCompany } from './types'

export default function FavouritesPage({
  auth,
  favourites,
  onLogin,
  onRemove,
  onShowMap,
}: {
  auth: Auth
  favourites: FavouriteCompany[] | null
  onLogin: () => void
  onRemove: (companyId: number) => void
  onShowMap: () => void
}) {
  if (auth.kind === 'loading') {
    return (
      <div className="status" role="status">
        <div className="spinner" />
        <p>Loading favourites…</p>
      </div>
    )
  }

  if (auth.kind !== 'user') {
    return (
      <div className="favourites">
        <div className="favourites-empty">
          <p>Log in to see your favourites.</p>
          <button type="button" className="button-primary" onClick={onLogin}>
            Log in
          </button>
        </div>
      </div>
    )
  }

  if (favourites === null) {
    return (
      <div className="status" role="status">
        <div className="spinner" />
        <p>Loading favourites…</p>
      </div>
    )
  }

  if (favourites.length === 0) {
    return (
      <div className="favourites">
        <div className="favourites-empty">
          <p>No favourites yet. Open a pin on the map and press ☆ to save a Company.</p>
          <button type="button" className="button-secondary" onClick={onShowMap}>
            Back to the map
          </button>
        </div>
      </div>
    )
  }

  return (
    <div className="favourites">
      <div className="favourites-inner">
        <h2 className="favourites-title">Favourites</h2>
        <div className="favourites-list">
          {favourites.map((company) => (
            <article className="favourite-card" key={company.companyId}>
              <header className="favourite-header">
                <div className="favourite-badges">
                  <span className="source-badge">{SOURCE_LABEL[company.source]}</span>
                  <span className={`status-pill status-${company.status}`}>
                    <span className="status-pill-dot" />
                    {STATUS[company.status].label}
                  </span>
                  {company.inactive ? <span className="inactive-tag">Inactive</span> : null}
                </div>
                <h3 className="favourite-name">{company.companyName}</h3>
              </header>
              <section className="popup-jobs">
                <div className="popup-section-heading">
                  <span>Open jobs</span>
                  <span className="popup-count">{company.jobs.length}</span>
                </div>
                {company.jobs.length === 0 ? (
                  <p className="popup-empty">No open jobs right now.</p>
                ) : (
                  <ul className="jobs">
                    {company.jobs.map((job) => {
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
                        </li>
                      )
                    })}
                  </ul>
                )}
              </section>
              {company.careersUrl ? (
                <a
                  className="popup-careers"
                  href={company.careersUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  Visit {company.careersIsWebsite ? 'website' : 'careers page'}{' '}
                  <span aria-hidden="true">↗</span>
                </a>
              ) : (
                <p className="popup-careers popup-careers-none">No careers page known</p>
              )}
              <div className="favourite-actions">
                <button
                  type="button"
                  className="button-secondary"
                  onClick={() => onRemove(company.companyId)}
                >
                  Remove
                </button>
              </div>
            </article>
          ))}
        </div>
      </div>
    </div>
  )
}
