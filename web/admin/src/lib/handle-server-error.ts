import { isAxiosError } from 'axios'
import { toast } from 'sonner'
import { ApiError } from '@/lib/api-client'

export function handleServerError(error: unknown) {
  if (import.meta.env.DEV) {
    // eslint-disable-next-line no-console
    console.log(error)
  }

  let errMsg = 'Something went wrong!'

  if (
    error &&
    typeof error === 'object' &&
    'status' in error &&
    Number(error.status) === 204
  ) {
    errMsg = 'No content.'
  }

  if (error instanceof ApiError) {
    errMsg = error.message
    if (error.requestId) {
      toast.error(errMsg, { description: `Request ID: ${error.requestId}` })
      return
    }
  } else if (isAxiosError(error)) {
    // Requests issued outside the shared client still surface a backend title.
    const title = error.response?.data?.title
    if (typeof title === 'string' && title.length > 0) {
      errMsg = title
    }
  }

  toast.error(errMsg)
}
