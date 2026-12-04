import { useQuery } from '../../shared/query/index.ts'
import { listSites, sitesKey } from './api.ts'

// A site by its short name, from the list the rail loads too.
export function useSite(key: string) {
  const sites = useQuery({ queryKey: sitesKey, queryFn: listSites })
  const site = sites.data?.find((candidate) => candidate.key === key.toLowerCase()) ?? null
  return { sites, site }
}
