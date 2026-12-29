import { type QueryClient, useQuery } from '@tanstack/react-query'
import { createRootRouteWithContext, Link, Outlet, useLocation } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'
import { metaQuery } from '@/api/queries'
import { PageMessage } from '@/components/page-message'
import { Badge } from '@/components/ui/badge'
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
  const { data: meta } = useQuery(metaQuery)
  const main = useRef<HTMLElement>(null)
  const pathname = useLocation({ select: (location) => location.pathname })
  const previous = useRef(pathname)

  // Screen readers and the keyboard continue from the new page, not from where the link was.
  useEffect(() => {
    if (previous.current !== pathname) main.current?.focus({ preventScroll: true })
    previous.current = pathname
  }, [pathname])

  return (
    <div className="flex min-h-dvh flex-col fit:has-data-fit:h-dvh">
      <header className="mx-auto flex w-full max-w-310 items-center justify-between gap-4 px-4 pt-2 sm:px-5">
        <Link
          to="/"
          className="inline-flex min-h-11 items-center font-semibold underline-offset-4 hover:underline"
        >
          Kampanyalar
        </Link>
        <div className="flex items-center gap-4">
          <Link
            to="/scenario"
            className="inline-flex min-h-11 items-center underline-offset-4 hover:underline aria-[current=page]:underline"
          >
            Senaryo modu
          </Link>
          {meta ? (
            <Badge variant="outline">{meta.mode === 'test' ? 'Test modu' : 'Canlı mod'}</Badge>
          ) : null}
        </div>
      </header>
      <main ref={main} tabIndex={-1} className="flex min-h-0 flex-1 flex-col outline-none">
        <Outlet />
      </main>
    </div>
  )
}

function HomeLink() {
  return (
    <Link to="/" className={buttonVariants()}>
      Ana sayfaya dön
    </Link>
  )
}
