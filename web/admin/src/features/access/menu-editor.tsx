import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useI18n, translate, type Locale } from '@/i18n'
import { toast } from 'sonner'
import { apiPut, getApiErrorStatus } from '@/lib/api-client'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { defaultMenuTitle, menuTitle } from '@/components/layout/menu-title'
import { QueryState } from '@/components/query-state'
import {
  buildMenuTree,
  flattenMenuTree,
  menuAncestors,
  menuParentOptions,
  visibleMenuTree,
  type MenuBranch,
} from './menu-tree'
import { menuConfigurationQuery, refreshAuthorization } from './queries'
import { ResourceTree, type ResourceTreeItem } from './resource-tree'
import { type MenuConfig, type MenuConfigNode } from './types'

const languages = ['zh-CN', 'en-US'] as const

function defaultTitle(node: MenuConfigNode, language: Locale) {
  return defaultMenuTitle(node, (key) => translate(language, key))
}

export function MenuEditor({ canEdit }: { canEdit: boolean }) {
  const query = useQuery(menuConfigurationQuery)
  return (
    <QueryState
      isLoading={query.isLoading}
      error={query.error}
      onRetry={() => void query.refetch()}
    >
      {query.data && <MenuForm saved={query.data} canEdit={canEdit} />}
    </QueryState>
  )
}

function MenuForm({ saved, canEdit }: { saved: MenuConfig; canEdit: boolean }) {
  const { t, locale } = useI18n()
  const qc = useQueryClient()
  const menuKey = menuConfigurationQuery.queryKey
  const [draft, setDraft] = useState<MenuConfig | null>(null)
  const [selectedCode, setSelectedCode] = useState('')
  const config = draft ?? saved
  const title = (node: MenuConfigNode) => menuTitle(node, locale, t)
  const tree = buildMenuTree(config.nodes)
  const active =
    config.nodes.find((node) => node.code === selectedCode) ??
    flattenMenuTree(tree)[0]
  const treeItems = (nodes: MenuBranch[]): ResourceTreeItem[] =>
    nodes.map((node) => ({
      code: node.code,
      title: title(node),
      group: !node.route_key,
      status: node.visible ? undefined : t('access.hidden'),
      children: treeItems(node.children),
    }))
  const save = useMutation({
    mutationFn: () =>
      apiPut<MenuConfig>('/api/v1/authz/menus', {
        expected_revision: config.authorization_revision,
        nodes: config.nodes.map((node) => {
          const title_overrides: Record<string, string> = {}
          for (const language of languages) {
            const value = node.title_overrides?.[language]?.trim()
            if (value && value !== defaultTitle(node, language)) {
              title_overrides[language] = value
            }
          }
          const { code, parent_code, sort_order, enabled } = node
          return { code, parent_code, sort_order, enabled, title_overrides }
        }),
      }),
    onSuccess: (next) => {
      qc.setQueryData(menuKey, next)
      setDraft(null)
      toast.success(t('access.menuSaved'))
      void refreshAuthorization()
    },
    onError: (error) => {
      if (getApiErrorStatus(error) !== 409) toast.error(error.message)
    },
  })
  const conflict =
    (!!draft &&
      draft.authorization_revision !== saved.authorization_revision) ||
    getApiErrorStatus(save.error) === 409
  const setNode = (
    code: string,
    update: (node: MenuConfigNode) => MenuConfigNode
  ) =>
    setDraft((previous) => {
      const current = previous ?? saved
      return {
        ...current,
        nodes: current.nodes.map((node) =>
          node.code === code ? update(node) : node
        ),
      }
    })
  const setTitle = (code: string, language: Locale, value?: string) =>
    setNode(code, (node) => {
      const overrides = { ...node.title_overrides }
      if (value === undefined) delete overrides[language]
      else overrides[language] = value
      return { ...node, title_overrides: overrides }
    })
  const preview = visibleMenuTree(tree)

  return (
    <div className='space-y-3'>
      <p className='text-sm text-muted-foreground'>{t('access.menuHint')}</p>
      {conflict && (
        <Alert variant='destructive'>
          <AlertDescription>
            {t('access.menuConflict')}
            <Button
              size='sm'
              variant='outline'
              onClick={async () => {
                await qc.invalidateQueries({ queryKey: menuKey })
                setDraft(null)
                save.reset()
              }}
            >
              {t('access.discardReload')}
            </Button>
          </AlertDescription>
        </Alert>
      )}
      <div className='grid min-w-0 items-start gap-3 md:grid-cols-[minmax(12rem,1fr)_2fr]'>
        <aside
          className='min-w-0 rounded-lg border p-2'
          aria-label={t('access.menuTree')}
        >
          <div className='max-h-80 overflow-auto md:max-h-[60svh]'>
            <ResourceTree
              nodes={treeItems(tree)}
              selection={{
                code: active?.code ?? '',
                onSelect: setSelectedCode,
              }}
            />
          </div>
        </aside>
        {active && (
          <div className='min-w-0 space-y-3 rounded-lg border p-3'>
            <div className='space-y-1'>
              <h2 className='font-medium break-words'>{title(active)}</h2>
              <p className='text-xs break-all text-muted-foreground'>
                {active.path || t('access.menuGroup')} · {active.code}
              </p>
            </div>
            <fieldset
              disabled={!canEdit || save.isPending}
              className='grid gap-3 sm:grid-cols-2'
            >
              {languages.map((language) => {
                const label = t(
                  language === 'zh-CN'
                    ? 'access.chineseTitle'
                    : 'access.englishTitle'
                )
                const id = `menu-title-${language}`
                const fallback = defaultTitle(active, language)
                const override = active.title_overrides?.[language]
                return (
                  <div key={language} className='space-y-1'>
                    <div className='flex min-h-8 items-center justify-between gap-1'>
                      <Label htmlFor={id}>{label}</Label>
                      {canEdit &&
                        override !== undefined &&
                        override !== fallback && (
                          <Button
                            type='button'
                            size='sm'
                            variant='ghost'
                            onClick={() => setTitle(active.code, language)}
                          >
                            {t('access.useDefaultTitle')}
                          </Button>
                        )}
                    </div>
                    <Input
                      id={id}
                      maxLength={100}
                      value={override ?? fallback}
                      placeholder={fallback}
                      onChange={(event) =>
                        setTitle(active.code, language, event.target.value)
                      }
                      onBlur={() => {
                        if (
                          override !== undefined &&
                          (!override.trim() || override.trim() === fallback)
                        ) {
                          setTitle(active.code, language)
                        }
                      }}
                    />
                  </div>
                )
              })}
              <div className='space-y-1'>
                <Label htmlFor='menu-parent'>{t('access.parentGroup')}</Label>
                <Select
                  value={active.parent_code || '__root__'}
                  disabled={!canEdit || save.isPending}
                  onValueChange={(value) =>
                    setNode(active.code, (node) => ({
                      ...node,
                      parent_code: value === '__root__' ? '' : value,
                    }))
                  }
                >
                  <SelectTrigger id='menu-parent' className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='__root__'>
                      {t('access.rootGroup')}
                    </SelectItem>
                    {menuParentOptions(tree, active.code).map((node) => (
                      <SelectItem key={node.code} value={node.code}>
                        {menuAncestors(config.nodes, node.code)
                          .map(title)
                          .join(' / ')}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <Label className='grid gap-1'>
                {t('access.sortOrder')}
                <Input
                  type='number'
                  value={active.sort_order}
                  onChange={(event) => {
                    const sortOrder = parseInt(event.target.value, 10) || 0
                    setNode(active.code, (node) => ({
                      ...node,
                      sort_order: sortOrder,
                    }))
                  }}
                />
              </Label>
              <Label>
                <Checkbox
                  checked={active.enabled}
                  disabled={!canEdit || save.isPending}
                  onCheckedChange={(value) =>
                    setNode(active.code, (node) => ({
                      ...node,
                      enabled: value === true,
                    }))
                  }
                />
                {t('access.showInNav')}
              </Label>
            </fieldset>
            <details className='rounded-md border'>
              <summary className='cursor-pointer p-2 text-sm font-medium'>
                {t('access.menuPreview')}
              </summary>
              <div className='px-2 pb-2'>
                {preview.length ? (
                  <ResourceTree nodes={treeItems(preview)} />
                ) : (
                  <p className='text-sm text-muted-foreground'>
                    {t('common.noResults')}
                  </p>
                )}
              </div>
            </details>
          </div>
        )}
      </div>
      {canEdit && (
        <div className='flex justify-end gap-2'>
          <Button
            variant='outline'
            disabled={!draft || save.isPending}
            onClick={() => {
              setDraft(null)
              save.reset()
            }}
          >
            {t('common.reset')}
          </Button>
          <Button
            disabled={!draft || save.isPending || conflict}
            onClick={() => save.mutate()}
          >
            {t('access.publishMenu')}
          </Button>
        </div>
      )}
    </div>
  )
}
