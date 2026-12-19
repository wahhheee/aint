import { RouterProvider } from 'react-router/dom'

import { native } from '@/platform/bridge'
import { AppViewport } from './AppViewport'
import { Providers } from './providers'
import { router } from './router'
import { AccessGate } from './AccessGate'

export function App() {
  const content = <RouterProvider router={router} />
  return (
    <Providers>
      {native ? (
        <AppViewport>
          <div className="min-h-0 flex-1 overflow-auto">{content}</div>
        </AppViewport>
      ) : (
        <AccessGate>{content}</AccessGate>
      )}
    </Providers>
  )
}
