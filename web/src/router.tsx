import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createRouter, type RouterHistory } from '@tanstack/react-router'
import { ApiError, ContractError } from './api/client'
import { LoadError, PageLoading } from './components/page-status'
import { routeTree } from './routeTree.gen'

const permanent = (error: Error) =>
  error instanceof ContractError || (error instanceof ApiError && error.status < 500)

export function createAppRouter(history?: RouterHistory) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: (tries, error) => tries < 2 && !permanent(error) } },
  })
  return createRouter({
    routeTree,
    history,
    context: { queryClient },
    defaultPreloadStaleTime: 0,
    defaultPendingComponent: PageLoading,
    defaultPendingMs: 300,
    defaultErrorComponent: LoadError,
    Wrap: ({ children }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    ),
  })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>
  }
}
