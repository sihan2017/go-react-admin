import { AxiosError, AxiosHeaders, type AxiosResponse } from 'axios'
import { describe, expect, it } from 'vitest'
import { ApiError, adminSignInLocation, getApiErrorStatus, type ApiEnvelope } from './api-client'

function axiosErrorWith(
  status: number,
  data: Partial<ApiEnvelope>
): AxiosError<ApiEnvelope> {
  const config = { headers: new AxiosHeaders() } as never
  const response = {
    data,
    status,
    statusText: String(status),
    headers: {},
    config,
  } as AxiosResponse<ApiEnvelope>
  return new AxiosError(
    'Request failed',
    'ERR_BAD_REQUEST',
    config,
    null,
    response
  )
}

describe('adminSignInLocation', () => {
  it('returns to the public Admin sign-in route with the full Admin target', () => {
    expect(adminSignInLocation('/admin/users', '?page=2')).toBe(
      '/admin/sign-in?return_to=%2Fadmin%2Fusers%3Fpage%3D2'
    )
  })
})

describe('ApiError', () => {
  it('preserves status, code, request id and detail from the backend envelope', () => {
    const error = new ApiError(
      '没有权限',
      axiosErrorWith(403, {
        code: 'FORBIDDEN',
        message: '没有权限',
        request_id: 'req-123',
        detail: { resource: 'org:user' },
        data: null,
      })
    )

    expect(error).toBeInstanceOf(Error)
    expect(error.name).toBe('ApiError')
    expect(error.message).toBe('没有权限')
    expect(error.status).toBe(403)
    expect(error.code).toBe('FORBIDDEN')
    expect(error.requestId).toBe('req-123')
    expect(error.detail).toEqual({ resource: 'org:user' })
  })

  it('falls back to status 0 when the request never reached the server', () => {
    const error = new ApiError(
      'Network Error',
      new AxiosError<ApiEnvelope>('Network Error', 'ERR_NETWORK')
    )

    expect(error.status).toBe(0)
    expect(error.code).toBeUndefined()
    expect(error.requestId).toBeUndefined()
  })

  it('exposes the status through getApiErrorStatus without depending on axios', () => {
    const apiError = new ApiError(
      'boom',
      axiosErrorWith(401, {
        code: 'UNAUTH',
        message: 'unauthorized',
        data: null,
      })
    )

    expect(getApiErrorStatus(apiError)).toBe(401)
    expect(getApiErrorStatus(new Error('plain'))).toBe(0)
    expect(getApiErrorStatus(null)).toBe(0)
  })
})
