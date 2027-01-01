export type HiringStatus = 'hiring' | 'open_application_only' | 'no_openings' | 'unknown'

export type Source = 'members' | 'thehub'

export type OtherPlace = {
  city: string
  locationId: number | null
}

export type Grade = 'A' | 'B' | 'C' | 'D'

export type JobRequirements = {
  field: string
  level: string
  mustHave: string[][]
}

export type Profile = {
  field: string
  level: string
  skills: string[]
}

export type ProfileData = {
  profile: Profile | null
  skills: string[]
}

export type Job = {
  id: number
  title: string
  url: string
  isNew: boolean
  openApplication: boolean
  remote: string
  skills: string[]
  otherPlaces: OtherPlace[]
  requirements: JobRequirements | null
  grade?: Grade | null
}

export type Location = {
  id: number
  companyId: number
  companyName: string
  kind: 'head_office' | 'branch'
  street: string
  postalCode: string
  city: string
  lat: number
  lon: number
  approximate: boolean
  careersUrl: string | null
  careersIsWebsite: boolean
  hasFeed: boolean
  status: HiringStatus
  jobs: Job[]
}

export type LocationsResponse = {
  locations: Location[]
}

export type User = {
  username: string
  email: string
}

export type Auth = { kind: 'loading' } | { kind: 'anonymous' } | { kind: 'user'; user: User }

export type JobNotification = {
  jobId: number
  title: string
  url: string
  companyName: string
  source: Source
  locationId: number
  firstSeenAt: string
  seen: boolean
}

export type FavouriteCompany = {
  companyId: number
  companyName: string
  source: Source
  inactive: boolean
  careersUrl: string | null
  careersIsWebsite: boolean
  status: HiringStatus
  jobs: Job[]
}
