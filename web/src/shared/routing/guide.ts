// The user documentation (the GitHub wiki, made from wiki/ in the repository), for what can't be done here.
// Every link to a guide goes through here.
const GUIDE = 'https://github.com/ownlabs-dev/owncms/wiki'

/** A page of the wiki by its file name without ".md" ("AI-programs"), optionally at a section's anchor. */
export function guideHref(page: string, section?: string): string {
  return `${GUIDE}/${page}${section ? `#${section}` : ''}`
}
