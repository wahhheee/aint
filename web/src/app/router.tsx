import { createBrowserRouter } from 'react-router'

import { LibraryPage } from '@/features/library/LibraryPage'
import { WorkDetailPage } from '@/features/work/WorkDetailPage'
import { appRoot } from '@/platform/bridge'

import { NotFound, RouteError } from './RouteError'
import { RootLayout } from './RootLayout'
import { ShellLayout } from './ShellLayout'

export const router = createBrowserRouter(
  [
    {
      element: <RootLayout />,
      hydrateFallbackElement: (
        <div role="status" className="grid h-full place-items-center bg-paper">
          <div className="size-6 rounded-full border-2 border-rule border-t-gold motion-safe:animate-spin" />
        </div>
      ),
      errorElement: <RouteError />,
      children: [
        {
          element: <ShellLayout />,
          children: [
            { index: true, element: <LibraryPage /> },
            { path: 'studio', element: <LibraryPage key="studio" studio /> },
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
  ],
  { basename: appRoot },
)
