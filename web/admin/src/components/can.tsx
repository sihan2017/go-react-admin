import type { ReactNode } from 'react'
import { useAuthStore } from '@/stores/auth-store'

interface CanProps {
  perm: string
  children: ReactNode
  fallback?: ReactNode
}

export function Can({ perm, children, fallback = null }: CanProps) {
  const hasPerm = useAuthStore((s) => s.auth.hasPermission(perm))
  return hasPerm ? <>{children}</> : <>{fallback}</>
}
