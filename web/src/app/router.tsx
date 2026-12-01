import { createBrowserRouter } from 'react-router'

import { LibraryPage } from '@/features/library/LibraryPage'
import { WorkDetailPage } from '@/features/work/WorkDetailPage'

import { NotFound, RouteError } from './RouteError'
import { RootLayout } from './RootLayout'
import { ShellLayout } from './ShellLayout'

export const router = createBrowserRouter([
  {
    element: <RootLayout />,
    errorElement: <RouteError />,
    children: [
      {
        element: <ShellLayout />,
        children: [
          { index: true, element: <LibraryPage /> },
          { path: 'works/:workId', element: <WorkDetailPage /> },
          {
            path: 'settings/:section?',
            lazy: async () => ({ Component: (await import('@/features/settings/SettingsPage')).SettingsPage }),
          },
          { path: '*', element: <NotFound /> },
        ],
      },
      {
        path: 'edit/:workId',
        lazy: async () => ({ Component: (await import('@/features/editor/EditorPage')).EditorPage }),
      },
      {
        path: 'play/:saveId',
        lazy: async () => ({ Component: (await import('@/features/reader/ReaderPage')).ReaderPage }),
      },
    ],
  },
])
