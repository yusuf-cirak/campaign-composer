import type { QueryClient } from '@tanstack/react-query'
import { createRootRouteWithContext, Link, Outlet } from '@tanstack/react-router'
import { PageMessage } from '@/components/page-message'
import { buttonVariants } from '@/components/ui/button'

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Layout,
  notFoundComponent: () => (
    <PageMessage title="Sayfa bulunamadı" description="Bu adreste bir sayfa yok.">
      <HomeLink />
    </PageMessage>
  ),
})

function Layout() {
  return (
    <main className="mx-auto max-w-7xl p-4">
      <Outlet />
    </main>
  )
}

function HomeLink() {
  return (
    <Link to="/" className={buttonVariants()}>
      Ana sayfaya dön
    </Link>
  )
}
