import { createFileRoute, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { SignIn } from '@/features/auth/sign-in'
import { useAuthStore } from '@/stores/auth-store'

const loginSearchSchema = z.object({
  redirect: z.string().optional(),
  return_to: z.string().optional(),
})

export const Route = createFileRoute('/(auth)/sign-in')({
  validateSearch: loginSearchSchema,
  beforeLoad: async () => {
    await useAuthStore.getState().auth.restoreSession()
    if (useAuthStore.getState().auth.authenticated) {
      throw redirect({ to: '/' })
    }
  },
  component: SignIn,
})
