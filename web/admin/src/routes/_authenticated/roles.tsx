import { createFileRoute } from '@tanstack/react-router'
import { AccessCenter } from '@/features/access'

export const Route = createFileRoute('/_authenticated/roles')({
  component: AccessCenter,
})
