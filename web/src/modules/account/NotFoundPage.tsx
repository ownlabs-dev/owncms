import { usePageTitle } from '../../shared/hooks/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { EmptyState } from '../../shared/ui/index.ts'

export function NotFoundPage() {
  usePageTitle('Page not found')
  return (
    <EmptyState title="Page not found" description="This page doesn't exist." action={<a href={hrefFor()}>Go to the start page</a>} />
  )
}
