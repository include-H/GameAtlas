import { computed, onMounted, ref, watch } from 'vue'
import type { Router } from 'vue-router'
import gamesService from '@/services/games.service'
import pendingIssuesService from '@/services/pending-issues.service'
import type { AdminGameDetail, GameListItem, PendingIssueCatalog, PendingIssueDefinition, PendingIssueDetailDefinition } from '@/services/types'
import { formatDisplayDate } from '@/utils/date'
import { withAssetWidth } from '@/utils/asset-url'
import { usePendingWorkbench } from '@/composables/usePendingWorkbench'
import { useUiStore } from '@/stores/ui'
import { createRequestGeneration } from '@/utils/request-generation'
const PLACEHOLDER_IMAGE = 'data:image/svg+xml,%3Csvg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"%3E%3Cpath fill="%23424242" d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z"/%3E%3C/svg%3E'

interface UsePendingCenterViewOptions {
  router: Router
  uiStore: ReturnType<typeof useUiStore>
}

const PENDING_HERO_IMAGE_WIDTH = 1280
const PENDING_CARD_IMAGE_WIDTH = 480

const getPendingCenterVisualImage = (game: GameListItem) => {
  const source = game.primary_screenshot || game.banner_image || game.cover_image || PLACEHOLDER_IMAGE
  return withAssetWidth(source, PENDING_HERO_IMAGE_WIDTH)
}

const getPendingCenterDisplayImage = (game: GameListItem) => {
  return withAssetWidth(game.cover_image || PLACEHOLDER_IMAGE, PENDING_CARD_IMAGE_WIDTH)
}

const formatPendingCenterDate = (value?: string | null) => {
  if (!value) return '未知时间'
  return formatDisplayDate(value) || '未知时间'
}

export const usePendingCenterView = ({
  router,
  uiStore,
}: UsePendingCenterViewOptions) => {
  const pendingIssueCatalog = ref<PendingIssueCatalog>({
    groups: [],
    details: [],
  })
  const editingGame = ref<AdminGameDetail | null>(null)
  const showEditModal = ref(false)
  const detailHeroFit = ref<'cover' | 'contain'>('cover')
  const detailHeroSrc = ref('')
  const detailHeroRequestId = ref(0)
  const editDetailRequests = createRequestGeneration()
  let suppressNextEditCloseInvalidation = false

  const {
    activeGame,
    changePage,
    pageGameCount,
    currentPage,
    pendingGames,
    getIssueEvaluation,
    getIgnoredIssueDetails,
    getVisibleIssueGroups,
    getVisibleIssueDetails,
    hasLoadFailure,
    pendingIssueIgnoredTotal,
    ignoreIssue,
    isSevereGame,
    isLoading,
    pendingIssueCounts,
    loadWorkbenchGames,
    resetFilters,
    restoreIssue,
    searchQuery,
    selectedIssue,
    showIgnored,
    sortBy,
    totalPages,
    totalPendingCount,
  } = usePendingWorkbench({
    addAlert: (message, type) => uiStore.addAlert(message, type),
  })

  const issueDefinitionFallbacks = computed<PendingIssueDefinition[]>(() => {
    // 2026-04-04: keep this fallback because /pending-issues only provides issue copy,
    // while pending_issue_counts already carries backend-native queue keys for this screen.
    // Impact: catalog fetch failures degrade labels only; filtering, counts, and queue semantics stay backend-defined.
    return Object.keys(pendingIssueCounts.value).map((key) => ({
      key,
      label: key,
      description: '待处理问题',
    }))
  })
  const pendingIssueDefinitions = computed<PendingIssueDefinition[]>(() => {
    return pendingIssueCatalog.value.groups.length > 0
      ? pendingIssueCatalog.value.groups
      : issueDefinitionFallbacks.value
  })
  const pendingIssueDefinitionMap = computed<Record<string, PendingIssueDefinition>>(() => {
    return pendingIssueDefinitions.value.reduce<Record<string, PendingIssueDefinition>>((acc, item) => {
      acc[item.key] = item
      return acc
    }, {})
  })
  const pendingIssueDetailDefinitionMap = computed<Record<string, PendingIssueDetailDefinition>>(() => {
    return pendingIssueCatalog.value.details.reduce<Record<string, PendingIssueDetailDefinition>>((acc, item) => {
      acc[item.key] = item
      return acc
    }, {})
  })

  const getPendingIssueLabel = (key?: string | null) => {
    if (!key) return '待处理'
    return pendingIssueDefinitionMap.value[key]?.label || '待处理'
  }

  const getPendingIssueDetailLabel = (key?: string | null) => {
    if (!key) return '待补充'
    return pendingIssueDetailDefinitionMap.value[key]?.label || '待补充'
  }

  const preloadDetailHero = (src: string) => {
    return new Promise<{ width: number; height: number } | null>((resolve) => {
      if (!src || src === PLACEHOLDER_IMAGE) {
        resolve(null)
        return
      }

      const image = new Image()
      image.onload = () => {
        resolve({
          width: image.naturalWidth,
          height: image.naturalHeight,
        })
      }
      image.onerror = () => resolve(null)
      image.src = src
    })
  }

  const updateDetailHero = async () => {
    const requestId = detailHeroRequestId.value + 1
    detailHeroRequestId.value = requestId

    const nextSrc = activeGame.value ? getPendingCenterVisualImage(activeGame.value) : PLACEHOLDER_IMAGE

    if (!nextSrc || nextSrc === PLACEHOLDER_IMAGE) {
      detailHeroFit.value = 'contain'
      detailHeroSrc.value = PLACEHOLDER_IMAGE
      return
    }

    const meta = await preloadDetailHero(nextSrc)
    if (requestId !== detailHeroRequestId.value) {
      return
    }

    const aspectRatio = meta?.width && meta?.height ? meta.width / meta.height : 1
    detailHeroFit.value = aspectRatio >= 1.5 ? 'cover' : 'contain'
    detailHeroSrc.value = nextSrc
  }

  watch(
    [activeGame, pendingGames],
    () => {
      void updateDetailHero()
    },
    { immediate: true },
  )

  const activeGameDetails = computed(() => {
    if (!activeGame.value) return []

    // 2026-04-07: pending detail reasons come from backend-native review override
    // semantics. Keep null distinct from text instead of fabricating empty strings.
    return getIssueEvaluation(activeGame.value).details.map((detail) => {
      const definition = pendingIssueDetailDefinitionMap.value[detail.key]
      return {
        key: detail.key,
        group: detail.group,
        label: definition?.label || getPendingIssueDetailLabel(detail.key),
        ignored: detail.ignored,
        reason: detail.reason ?? null,
      }
    })
  })

  const selectGame = (game: GameListItem) => {
    activeGame.value = game
  }

  const toggleIssueFilter = (key: string) => {
    selectedIssue.value = selectedIssue.value === key ? undefined : key
  }

  const openEdit = async (game: GameListItem) => {
    if (!game.public_id) return
    suppressNextEditCloseInvalidation = showEditModal.value
    editingGame.value = null
    showEditModal.value = false
    const request = editDetailRequests.begin()
    try {
      const detail = await gamesService.getAdminGameDetail(game.public_id)
      if (!request.isCurrent()) return
      editingGame.value = detail
      showEditModal.value = true
    } catch {
      if (!request.isCurrent()) return
      uiStore.addAlert('加载游戏详情失败', 'error')
    }
  }

  const openWiki = (game: GameListItem) => {
    if (!game.public_id) return
    router.push({
      name: 'wiki-edit',
      params: { publicId: game.public_id },
    })
  }

  const viewGame = (game: GameListItem) => {
    if (!game.public_id) return
    router.push({
      name: 'game-detail',
      params: { publicId: game.public_id },
    })
  }

  const openMedia = (game: GameListItem | null) => {
    if (!game?.public_id) return
    router.push({
      name: 'game-media',
      params: { publicId: game.public_id },
    })
  }

  const refreshWorkbench = async () => {
    await loadWorkbenchGames()
  }

  const handleEditSuccess = async () => {
    editDetailRequests.invalidate()
    showEditModal.value = false
    await loadWorkbenchGames()
  }

  const handleEditSync = async () => {
    const currentPublicId = editingGame.value?.public_id
    if (currentPublicId) {
      const request = editDetailRequests.begin()
      try {
        const detail = await gamesService.getAdminGameDetail(currentPublicId)
        if (request.isCurrent()) {
          editingGame.value = detail
        }
      } catch {
        if (request.isCurrent()) {
          uiStore.addAlert('保存已生效，但编辑器未刷新到最新数据，请稍后重试', 'warning')
        }
      }
    }
    await loadWorkbenchGames()
  }

  watch(showEditModal, (visible) => {
    if (!visible) {
      if (suppressNextEditCloseInvalidation) {
        suppressNextEditCloseInvalidation = false
        return
      }
      editDetailRequests.invalidate()
    }
  })

  onMounted(async () => {
    try {
      pendingIssueCatalog.value = await pendingIssuesService.getCatalog()
    } catch {
      uiStore.addAlert('加载待处理问题目录失败，已使用后端队列数据继续渲染', 'warning')
    }
    await loadWorkbenchGames()
  })

  return {
    activeGame,
    activeGameDetails,
    changePage,
    pageGameCount,
    currentPage,
    detailHeroFit,
    detailHeroSrc,
    editingGame,
    pendingGames,
    formatDate: formatPendingCenterDate,
    getDisplayImage: getPendingCenterDisplayImage,
    getIgnoredIssueDetails,
    getPendingIssueDetailLabel,
    getPendingIssueLabel,
    getVisibleIssueDetails,
    getVisibleIssueGroups,
    handleEditSuccess,
    handleEditSync,
    hasLoadFailure,
    ignoreIssue,
    pendingIssueIgnoredTotal,
    isLoading,
    isSevereGame,
    pendingIssueCounts,
    openEdit,
    openWiki,
    pendingIssueDefinitions,
    openMedia,
    refreshWorkbench,
    resetFilters,
    restoreIssue,
    searchQuery,
    selectGame,
    selectedIssue,
    showEditModal,
    showIgnored,
    sortBy,
    toggleIssueFilter,
    totalPages,
    totalPendingCount,
    viewGame,
  }
}
