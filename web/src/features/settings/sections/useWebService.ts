import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import { hostAction } from '@/platform/bridge'

type WebStatus = { running: boolean; lan: boolean; port: number; urls: string[] }
type WebOptions = { lan: boolean; port: number; allowOpen: boolean }

const webKey = ['webService'] as const

async function status() {
  return JSON.parse(await hostAction('webStatus')) as WebStatus
}

export function useWebService(active: boolean) {
  const client = useQueryClient()
  const query = useQuery({
    queryKey: webKey,
    queryFn: status,
    enabled: active,
    retry: false,
    refetchOnWindowFocus: true,
    refetchInterval: (q) => (q.state.data?.running ? 5000 : false),
  })
  const change = useMutation({
    mutationFn: async (options: WebOptions | null) => {
      const result = options ? await hostAction('startWeb', JSON.stringify(options)) : await hostAction('stopWeb')
      return JSON.parse(result) as WebStatus
    },
    onMutate: () => client.cancelQueries({ queryKey: webKey }),
    onSuccess: (state) => client.setQueryData(webKey, state),
    onError: (error) => {
      toast.error(errorMessage(error))
      void query.refetch()
    },
  })
  return { query, change }
}
