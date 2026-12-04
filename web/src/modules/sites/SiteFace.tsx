import { siteHue, siteInitials } from './rules.ts'
import type { Site } from './types.ts'

export function SiteFace({ site }: { site: Pick<Site, 'id' | 'name'> }) {
  return (
    <span className="site-face" data-hue={siteHue(site.id)} aria-hidden="true">
      {siteInitials(site.name)}
    </span>
  )
}
