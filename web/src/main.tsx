import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { refreshSessionOnUnauthorized } from './api/queries'
import { restoreEmbedToken } from './embedAuth'
import './styles/global.css'

// In a third-party iframe the session cookie is blocked; reuse the bearer token
// from the last popup sign-in before the first query runs.
if (window.self !== window.top) restoreEmbedToken()

const queryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (error, query) => refreshSessionOnUnauthorized(queryClient, error, query.queryKey),
  }),
  mutationCache: new MutationCache({
    onError: (error) => refreshSessionOnUnauthorized(queryClient, error),
  }),
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      retry: false,
      refetchOnWindowFocus: false,
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
)
