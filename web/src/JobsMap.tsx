import { type FilterSpecification, type GeoJSONSource, setWorkerUrl } from 'maplibre-gl'
import maplibreWorkerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import MapView, {
  AttributionControl,
  GeolocateControl,
  Layer,
  type MapLayerMouseEvent,
  type MapRef,
  Source as MapSource,
  NavigationControl,
  type ViewStateChangeEvent,
} from 'react-map-gl/maplibre'
import Controls from './Controls'
import { filterLocations, gradeCounts, narrowJobs, skillCounts } from './filter'
import { boundsOf, STATUS, STATUS_ORDER, spreadOverlaps, toFeatureCollection } from './geo'
import LocationPopup from './LocationPopup'
import { readItem } from './storage'
import type { Theme } from './theme'
import type { Grade, HiringStatus, Location, Source } from './types'
import { loadView, saveView } from './view'

setWorkerUrl(maplibreWorkerUrl)

const MAP_STYLE: Record<Theme, string> = {
  light: 'https://tiles.openfreemap.org/styles/liberty',
  dark: 'https://tiles.openfreemap.org/styles/dark',
}

const LABEL: Record<Theme, { text: string; halo: string }> = {
  light: { text: '#020618', halo: '#ffffff' },
  dark: { text: '#f8fafc', halo: '#020618' },
}

const NO_SKILLS: ReadonlySet<string> = new Set()
const NO_GRADES: ReadonlySet<Grade> = new Set()

const clusterFilter: FilterSpecification = ['has', 'point_count']
const pointFilter: FilterSpecification = ['!', ['has', 'point_count']]
const jobCountFilter: FilterSpecification = [
  'all',
  ['!', ['has', 'point_count']],
  ['>', ['get', 'jobCount'], 0],
]

export default function JobsMap({
  theme,
  source,
  onSourceChange,
  locations,
  hasProfile,
  onCompanyRechecked,
  favouriteIds,
  onToggleFavourite,
  focusLocationId,
  onFocusDone,
  onLocationOpened,
}: {
  theme: Theme
  source: Source
  onSourceChange: (source: Source) => void
  locations: Location[]
  hasProfile: boolean
  onCompanyRechecked: (companyId: number, updated: Location[]) => void
  favouriteIds: ReadonlySet<number>
  onToggleFavourite: (companyId: number) => void
  focusLocationId: number | null
  onFocusDone: () => void
  onLocationOpened: (location: Location) => void
}) {
  const mapRef = useRef<MapRef>(null)
  const [statuses, setStatuses] = useState<ReadonlySet<HiringStatus>>(() => new Set(STATUS_ORDER))
  const [query, setQuery] = useState('')
  const [skills, setSkills] = useState<ReadonlySet<string>>(NO_SKILLS)
  const [grades, setGrades] = useState<ReadonlySet<Grade>>(NO_GRADES)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const activeGrades = hasProfile ? grades : NO_GRADES

  const placed = useMemo(() => spreadOverlaps(locations), [locations])
  const availableSkills = useMemo(() => skillCounts(locations), [locations])
  const jobsPerGrade = useMemo(() => gradeCounts(locations), [locations])
  const visible = useMemo(
    () => filterLocations(placed, statuses, query, skills, activeGrades),
    [placed, statuses, query, skills, activeGrades],
  )
  const data = useMemo(() => toFeatureCollection(visible), [visible])

  const toggleStatus = useCallback((status: HiringStatus) => {
    setStatuses((current) => {
      const next = new Set(current)
      if (next.has(status)) {
        next.delete(status)
      } else {
        next.add(status)
      }
      return next
    })
  }, [])

  const toggleSkill = useCallback((skill: string) => {
    setSkills((current) => {
      const next = new Set(current)
      if (next.has(skill)) {
        next.delete(skill)
      } else {
        next.add(skill)
      }
      return next
    })
  }, [])

  const clearSkills = useCallback(() => setSkills(NO_SKILLS), [])

  const toggleGrade = useCallback((grade: Grade) => {
    setGrades((current) => {
      const next = new Set(current)
      if (next.has(grade)) {
        next.delete(grade)
      } else {
        next.add(grade)
      }
      return next
    })
  }, [])

  const clearGrades = useCallback(() => setGrades(NO_GRADES), [])

  const selectedEntry = useMemo(() => {
    if (selectedId === null) {
      return null
    }
    const full = placed.find((location) => location.id === selectedId)
    if (!full) {
      return null
    }
    const narrowed = narrowJobs(full, skills, activeGrades)
    return { location: narrowed, hiddenJobs: full.jobs.length - narrowed.jobs.length }
  }, [placed, selectedId, skills, activeGrades])
  const selected = selectedEntry?.location ?? null
  const hiddenJobs = selectedEntry?.hiddenJobs ?? 0

  const select = useCallback(
    (
      locationId: number,
      activeSkills: ReadonlySet<string> = skills,
      activeGradeSet: ReadonlySet<Grade> = activeGrades,
    ) => {
      setSelectedId(locationId)
      const target = placed.find((location) => location.id === locationId)
      if (target) {
        onLocationOpened(narrowJobs(target, activeSkills, activeGradeSet))
      }
    },
    [placed, onLocationOpened, skills, activeGrades],
  )

  const initialViewState = useMemo(() => {
    const saved = loadView(readItem('map-view'))
    if (saved) {
      return saved
    }
    return { bounds: boundsOf(locations), fitBoundsOptions: { padding: 40 } }
  }, [locations])

  const handleMoveEnd = useCallback((event: ViewStateChangeEvent) => {
    saveView({
      longitude: event.viewState.longitude,
      latitude: event.viewState.latitude,
      zoom: event.viewState.zoom,
    })
  }, [])

  const handleClick = useCallback(
    (event: MapLayerMouseEvent) => {
      const map = mapRef.current
      const feature = event.features?.[0]
      if (!map || !feature) {
        return
      }

      if (feature.layer?.id === 'clusters') {
        const clusterId = Number(feature.properties?.cluster_id)
        const source = map.getSource('locations') as GeoJSONSource | undefined
        if (!source || Number.isNaN(clusterId)) {
          return
        }
        void source.getClusterExpansionZoom(clusterId).then((zoom) => {
          map.easeTo({ center: event.lngLat, zoom })
        })
        return
      }

      if (feature.layer?.id === 'points') {
        select(Number(feature.properties?.id))
      }
    },
    [select],
  )

  const handleMouseMove = useCallback((event: MapLayerMouseEvent) => {
    const map = mapRef.current
    if (!map) {
      return
    }
    map.getCanvas().style.cursor = event.features && event.features.length > 0 ? 'pointer' : ''
  }, [])

  const handleMouseLeave = useCallback(() => {
    const map = mapRef.current
    if (map) {
      map.getCanvas().style.cursor = ''
    }
  }, [])

  const flyTo = useCallback(
    (
      locationId: number,
      activeSkills: ReadonlySet<string> = skills,
      activeGradeSet: ReadonlySet<Grade> = activeGrades,
    ) => {
      const target = placed.find((location) => location.id === locationId)
      if (!target) {
        return
      }
      select(locationId, activeSkills, activeGradeSet)
      mapRef.current?.flyTo({ center: [target.lon, target.lat], zoom: 16 })
    },
    [placed, select, skills, activeGrades],
  )

  useEffect(() => {
    if (focusLocationId === null) {
      return
    }
    setSkills(NO_SKILLS)
    setGrades(NO_GRADES)
    flyTo(focusLocationId, NO_SKILLS, NO_GRADES)
    onFocusDone()
  }, [focusLocationId, flyTo, onFocusDone])

  const isOnMap = useCallback(
    (locationId: number) => locations.some((location) => location.id === locationId),
    [locations],
  )

  const handleSourceChange = useCallback(
    (next: Source) => {
      setSkills(NO_SKILLS)
      onSourceChange(next)
    },
    [onSourceChange],
  )

  return (
    <div className="map-shell">
      <MapView
        ref={mapRef}
        mapStyle={MAP_STYLE[theme]}
        attributionControl={false}
        initialViewState={initialViewState}
        interactiveLayerIds={['clusters', 'points']}
        onClick={handleClick}
        onMouseMove={handleMouseMove}
        onMouseLeave={handleMouseLeave}
        onMoveEnd={handleMoveEnd}
        style={{ width: '100%', height: '100%' }}
      >
        <NavigationControl position="top-right" />
        <GeolocateControl position="top-right" positionOptions={{ enableHighAccuracy: true }} />
        <AttributionControl customAttribution="Geocoding: Digitransit" />
        <MapSource
          id="locations"
          type="geojson"
          data={data}
          cluster
          clusterRadius={50}
          clusterMaxZoom={15}
        >
          <Layer
            id="clusters"
            type="circle"
            filter={clusterFilter}
            paint={{
              'circle-color': '#0f172b',
              'circle-radius': ['step', ['get', 'point_count'], 16, 10, 20, 50, 26],
              'circle-stroke-color': '#ffffff',
              'circle-stroke-width': 2,
            }}
          />
          <Layer
            id="cluster-count"
            type="symbol"
            filter={clusterFilter}
            layout={{
              'text-field': '{point_count_abbreviated}',
              'text-font': ['Noto Sans Bold'],
              'text-size': 12,
            }}
            paint={{ 'text-color': '#ffffff' }}
          />
          <Layer
            id="points"
            type="circle"
            filter={pointFilter}
            paint={{
              'circle-color': [
                'match',
                ['get', 'status'],
                'hiring',
                STATUS.hiring.color,
                'open_application_only',
                STATUS.open_application_only.color,
                'no_openings',
                STATUS.no_openings.color,
                'unknown',
                STATUS.unknown.color,
                '#62748e',
              ],
              'circle-radius': 8,
              'circle-stroke-color': [
                'match',
                ['get', 'status'],
                'unknown',
                STATUS.unknown.stroke ?? '#62748e',
                '#ffffff',
              ],
              'circle-stroke-width': 2,
            }}
          />
          <Layer
            id="job-count"
            type="symbol"
            filter={jobCountFilter}
            minzoom={12}
            layout={{
              'text-field': ['concat', ['to-string', ['get', 'jobCount']], ' jobs'],
              'text-font': ['Noto Sans Bold'],
              'text-size': 12,
              'text-anchor': 'top',
              'text-offset': [0, 1.2],
            }}
            paint={{
              'text-color': LABEL[theme].text,
              'text-halo-color': LABEL[theme].halo,
              'text-halo-width': 1.5,
            }}
          />
        </MapSource>
        {selected ? (
          <LocationPopup
            key={selected.id}
            location={selected}
            onClose={() => setSelectedId(null)}
            onFlyTo={flyTo}
            isOnMap={isOnMap}
            onCompanyRechecked={onCompanyRechecked}
            isFavourite={favouriteIds.has(selected.companyId)}
            onToggleFavourite={onToggleFavourite}
            hiddenJobs={hiddenJobs}
          />
        ) : null}
      </MapView>
      <Controls
        source={source}
        onSourceChange={handleSourceChange}
        query={query}
        onQueryChange={setQuery}
        statuses={statuses}
        onToggleStatus={toggleStatus}
        hasProfile={hasProfile}
        gradeCounts={jobsPerGrade}
        grades={grades}
        onToggleGrade={toggleGrade}
        onClearGrades={clearGrades}
        availableSkills={availableSkills}
        skills={skills}
        onToggleSkill={toggleSkill}
        onClearSkills={clearSkills}
        shown={visible.length}
        total={locations.length}
      />
    </div>
  )
}
