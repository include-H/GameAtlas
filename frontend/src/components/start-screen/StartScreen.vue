<template>
  <Teleport to="body">
    <Transition name="start-screen-overlay" @leave="onOverlayLeave">
      <div
        v-if="visible"
        ref="wrapperRef"
        class="start-screen-wrapper"
        :class="{ 'is-launching': launching }"
        tabindex="-1"
        @keydown.esc="handleClose"
      >
        <shared-ambient-background force-enabled source-mode="global" sharp />
        <div class="start-screen-scrim" @click="handleClose" />

        <div class="start-screen" @wheel.passive="handleWheel" @click.self="handleClose">
          <header class="start-screen__header">
            <div>
              <h1 class="start-screen__heading">开始</h1>
            </div>

            <div class="start-screen__header-actions">
              <span v-if="canEdit" class="start-screen__admin-name">
                {{ adminDisplayName || '管理员' }}
              </span>
              <template v-if="!isEditing && canEdit">
                <a-tooltip content="编辑磁贴">
                  <a-button
                    class="app-text-action-btn start-screen__edit-button"
                    type="text"
                    shape="circle"
                    aria-label="编辑磁贴"
                    @click="emit('startEdit')"
                  >
                    <template #icon><icon-edit /></template>
                  </a-button>
                </a-tooltip>
              </template>
              <template v-else-if="isEditing">
                <a-button class="app-text-action-btn" type="text" :disabled="isSaving" @click="emit('cancelEdit')">
                  取消
                </a-button>
                <a-button type="primary" :loading="isSaving" @click="emit('saveEdit')">
                  保存
                </a-button>
              </template>
            </div>
          </header>

          <p v-if="isEditing && saveError" class="start-screen__save-error">{{ saveError }}</p>

          <div v-if="isLoading && tiles.length === 0" class="start-screen__state">
            <a-spin :size="28" />
            <p>正在铺开你的磁贴...</p>
          </div>

          <div v-else-if="hasLoadFailure && tiles.length === 0" class="start-screen__state">
            <icon-exclamation-circle />
            <p>开始屏幕加载失败</p>
            <a-button type="primary" @click="emit('retry')">重试</a-button>
          </div>

          <div v-else-if="tiles.length === 0 && !isEditing" class="start-screen__state">
            <icon-star />
            <p>还没有磁贴</p>
            <a-space v-if="!isEditing">
              <a-button @click="handleBrowseGames">去游戏库逛逛</a-button>
            </a-space>
          </div>

          <div
            v-else
            ref="metroAreaRef"
            class="start-screen__metro"
            :class="{ 'is-editing': isEditing }"
            @click.self="handleClose"
          >
            <div class="start-screen__groups">
              <section
                v-for="(group, groupIndex) in visibleGroups"
                :key="group.columnIndex"
                class="start-screen__group"
                :class="{ 'is-column-insertion': isColumnInsertionBefore(groupIndex) }"
                :style="{
                  '--start-group-cols': groupCols(group),
                  '--start-group-rows': START_SCREEN_GROUP_MAX_ROWS,
                }"
                :data-start-screen-cell="true"
                :data-column-index="group.columnIndex"
                data-row="0"
                data-col="0"
              >
                <div
                  class="start-screen__group-header"
                  :style="{ '--start-tile-enter-delay': groupEnterDelay(groupIndex) }"
                >
                  <button
                    v-if="isEditing"
                    class="start-screen__group-drag"
                    type="button"
                    :aria-label="`拖动整列 ${group.columnIndex + 1}`"
                    title="拖动整列排序"
                    @pointerdown="onColumnHeaderPointerDown(group.columnIndex, $event)"
                  >
                    <icon-drag-arrow />
                  </button>
                  <input
                    v-if="isEditing"
                    class="start-screen__group-name-input"
                    :value="columnNameOf(group.columnIndex)"
                    :placeholder="`组 ${group.columnIndex + 1}`"                    @change="handleRenameColumn(group.columnIndex, $event)"
                  >
                  <span v-else class="start-screen__group-name">{{ columnNameOf(group.columnIndex) }}</span>
                  <button
                    v-if="isEditing && !columnHasTiles(group.columnIndex)"
                    class="app-text-action-btn start-screen__group-remove"
                    type="button"
                    :aria-label="`删除空组 ${group.columnIndex + 1}`"
                    @click="emit('removeColumn', group.columnIndex)"
                  >
                    <icon-close />
                  </button>
                </div>

                <div class="start-screen__group-grid-row">
                  <div class="start-screen__group-grid">
                    <template v-if="isEditing">
                      <div
                        v-for="cell in groupCells(group)"
                        :key="`cell-${cell.row}-${cell.col}`"
                        class="start-screen__drop-cell"
                        :data-start-screen-cell="true"
                        :data-column-index="group.columnIndex"
                        :data-row="cell.row"
                        :data-col="cell.col"
                        :style="{ gridColumnStart: cell.col + 1, gridRowStart: cell.row + 1 }"
                      />
                      <div
                        v-if="dropTargetRect(group.columnIndex)"
                        class="start-screen__drop-target"
                        :style="dropTargetStyle(group.columnIndex)"
                      />
                    </template>
                    <TransitionGroup
                      name="metro-tile"
                      tag="div"
                      class="start-screen__group-tiles"
                      @enter="onTileEnter"
                      @leave="onTileLeave"
                    >
                      <div
                        v-for="(slot, slotIndex) in group.slots"
                        :key="slot.tile.game_id"
                        :class="[
                          'start-screen__tile-slot',
                          `start-screen__tile-slot--${slot.tile.tile_size}`,
                          { 'start-screen__tile-slot--dragging': isDraggedTile(slot.tile) },
                          { 'start-screen__tile-slot--target': isDropTarget(group.columnIndex, slot.row, slot.col) },
                        ]"
                        :style="{
                          gridColumnStart: slot.col + 1,
                          gridColumnEnd: slot.col + 1 + tileSpan(slot.tile.tile_size).cols,
                          gridRowStart: slot.row + 1,
                          gridRowEnd: slot.row + 1 + tileSpan(slot.tile.tile_size).rows,
                          '--start-tile-enter-delay': tileEnterDelay(groupIndex, slotIndex),
                          '--start-tile-leave-delay': tileLeaveDelay(groupIndex, slotIndex),
                        }"
                        :data-tile-index="slot.globalIndex"
                        :data-start-screen-cell="true"
                        :data-column-index="group.columnIndex"
                        :data-row="slot.row"
                        :data-col="slot.col"
                        @pointerdown="onTilePointerDown(slot.globalIndex, $event)"
                      >
                        <MetroTile
                          :tile="slot.tile"
                          :color-index="slot.globalIndex"
                          :editing="isEditing"
                          :animate="animatedTileIds.has(slot.tile.game_id)"
                          @select="handleTileSelect"
                          @select-image="handleSelectImage"
                          @resize="emit('resize', $event)"
                          @remove="emit('remove', $event)"
                        />
                      </div>
                    </TransitionGroup>
                  </div>

                  <div
                    v-if="isEditing"
                    class="start-screen__group-append-col"
                    :class="{ 'start-screen__group-append--target': isDropTarget(group.columnIndex, 0, groupCols(group)) }"
                    :data-start-screen-cell="true"
                    :data-column-index="group.columnIndex"
                    data-row="0"
                    :data-col="groupCols(group)"
                    :title="`追加列 ${groupCols(group) + 1}`"
                  >
                    <icon-plus />
                  </div>
                </div>
              </section>

              <button
                v-if="isEditing"
                type="button"
                class="start-screen__new-column"
                :class="{ 'start-screen__new-column--target': isNewColumnTarget || isColumnInsertionAtEnd }"
                :data-start-screen-cell="true"
                :data-column-index="newColumnIndex"
                data-row="0"
                data-col="0"
                @click="handleAddColumn"
              >
                <icon-plus />
                <span>新列</span>
              </button>
            </div>

            <div
              v-if="dragState && dragPointer && draggedTile"
              class="start-screen__drag-ghost"
              :class="`start-screen__drag-ghost--${draggedTile.tile_size}`"
              :style="{ left: `${dragPointer.x}px`, top: `${dragPointer.y}px` }"
            >
              <MetroTile :tile="draggedTile" :color-index="dragState.fromIndex" :editing="false" :animate="false" />
            </div>
            <div
              v-if="columnDrag"
              class="start-screen__column-ghost"
              :style="{ left: `${dragPointer?.x ?? 0}px`, top: `${dragPointer?.y ?? 0}px` }"
            >
              <icon-drag-arrow />
              {{ columnNameOf(columnDrag.fromIndex) }}
            </div>
          </div>

          <div class="start-screen__desktop-hint" @click="handleClose">
            <icon-desktop />
            <span>回到桌面</span>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>

  <tile-image-selector
    :visible="imageSelectorVisible"
    :image="selectorImage"
    :focus-x="selectorFocusX"
    :focus-y="selectorFocusY"
    :flip-images="selectorFlipImages"
    :max-flip-images="SELECTOR_MAX_FLIP_IMAGES"
    :candidates="selectorCandidates"
    @confirm="handleImageConfirm"
    @cancel="imageSelectorVisible = false"
  />

  <div v-if="launch" ref="launchHostEl" class="start-screen-launch-host">
    <div ref="launchTileEl" class="start-screen-launch-tile" :style="launchTileStyle">
      <img
        v-if="launch.image"
        :src="launch.image"
        :style="launchFocusStyle"
        :alt="launch.title"
        class="start-screen-launch-tile__cover"
      >
      <span v-else class="start-screen-launch-tile__fallback">{{ launch.initial }}</span>
      <span class="start-screen-launch-tile__label">{{ launch.title }}</span>
    </div>
    <div ref="launchTitleEl" class="start-screen-launch-title">{{ launch.title }}</div>
    <div ref="launchLoadingEl" class="start-screen-launch-loading">
      <a-spin :size="22" />
      <span>正在加载...</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  IconClose,
  IconDesktop,
  IconDragArrow,
  IconEdit,
  IconExclamationCircle,
  IconPlus,
  IconStar,
} from '@arco-design/web-vue/es/icon'
import MetroTile from './MetroTile.vue'
import TileImageSelector, { type TileImageCandidateGroup } from './TileImageSelector.vue'
import SharedAmbientBackground from '@/components/SharedAmbientBackground.vue'
import type { StartScreenColumn, StartScreenTile, StartScreenTileSize } from '@/services/types'
import {
  findStartScreenDropTarget,
  layoutStartScreenTiles,
  START_SCREEN_FREE_COLS,
  START_SCREEN_GROUP_MAX_ROWS,
} from '@/utils/start-screen-layout'
import type { PackedStartScreenGroup } from '@/utils/start-screen-layout'
import gamesService from '@/services/games.service'
import { withAssetWidth, withOriginalWebp } from '@/utils/asset-url'
import { GAME_DETAIL_RETURN_QUERY } from '@/utils/navigation'
import { createRequestGeneration } from '@/utils/request-generation'
import { metroTileColor } from '@/utils/start-screen-colors'

const TILE_SPANS: Record<StartScreenTileSize, { rows: number; cols: number }> = {
  small: { rows: 2, cols: 2 },
  wide: { rows: 2, cols: 4 },
  large: { rows: 4, cols: 4 },
}

const props = defineProps<{
  visible: boolean
  tiles: StartScreenTile[]
  columns: StartScreenColumn[]
  canEdit: boolean
  adminDisplayName: string
  isLoading: boolean
  hasLoadFailure: boolean
  isEditing: boolean
  isSaving: boolean
  saveError: string | null
}>()

const emit = defineEmits<{
  close: []
  retry: []
  startEdit: []
  cancelEdit: []
  saveEdit: []
  select: [publicId: string]
  resize: [gameId: number]
  remove: [gameId: number]
  applyPlacement: [gameId: number, columnIndex: number, row: number, col: number]
  addColumn: []
  removeColumn: [index: number]
  moveColumn: [from: number, to: number]
  applyImage: [gameId: number, imagePath: string, focusX: number, focusY: number, flipImages: string[]]
  renameColumn: [index: number, name: string]
}>()

const router = useRouter()
const wrapperRef = ref<HTMLElement | null>(null)
const metroAreaRef = ref<HTMLElement | null>(null)
const imageSelectorVisible = ref(false)
const selectorGameId = ref<number | null>(null)
const selectorImage = ref('')
const selectorFocusX = ref(50)
const selectorFocusY = ref(50)
const selectorFlipImages = ref<string[]>([])
const selectorCandidates = ref<TileImageCandidateGroup[]>([])
const selectorDetailRequests = createRequestGeneration()

// 轮播帧选择对所有尺寸开放（方形磁贴预留，切到宽磁贴后生效），上限与后端一致。
const SELECTOR_MAX_FLIP_IMAGES = 3

// 活磁贴限流：全屏下磁贴可能很多，每次进入只随机抽一部分宽磁贴运行动画，
// 控制合成层与换图开销；下一次进入重新抽。
const ANIMATED_TILE_CAP = 6
const animatedTileIds = ref<Set<number>>(new Set())
let animatedTilesRolled = false

watch(() => props.visible, (value) => {
  if (!value) {
    animatedTilesRolled = false
  }
})

watch(() => props.tiles, (tiles) => {
  if (!props.visible || animatedTilesRolled || tiles.length === 0) return
  animatedTilesRolled = true
  const candidates = tiles.filter(
    (tile) => tile.tile_size === 'wide' && tile.image_path && (tile.flip_images?.length ?? 0) > 0,
  )
  const shuffled = [...candidates].sort(() => Math.random() - 0.5)
  animatedTileIds.value = new Set(shuffled.slice(0, ANIMATED_TILE_CAP).map((tile) => tile.game_id))
}, { deep: true })

interface TileDragState {
  gameId: number
  fromIndex: number
  targetColumnIndex: number
  targetRow: number
  targetCol: number
}

// 整列重排：拖动手柄进入列拖拽。换位语义——targetIndex 为指针所在列索引
// （0..columns.length，length 表示末尾空白区，落位时与最后一列换位）。
interface ColumnDragState {
  fromIndex: number
  targetIndex: number
}

const dragState = ref<TileDragState | null>(null)
const dragPointer = ref<{ x: number; y: number } | null>(null)
const columnDrag = ref<ColumnDragState | null>(null)
let pendingColumnDrag: number | null = null
let pendingDrag: { gameId: number; fromIndex: number } | null = null
let dragStart: { x: number; y: number } | null = null
let edgeScrollFrame: number | null = null
let capturedPointerId: number | null = null

// 长按进入拖拽：按住不动超过该时长即"拿起"磁贴（无需先移动 6px）。
const PRESS_DRAG_DELAY = 500
let pressTimer: number | null = null

const beginTileDrag = () => {
  if (!pendingDrag) return
  if (dragState.value) return
  const fromTile = props.tiles[pendingDrag.fromIndex]
  dragState.value = {
    gameId: pendingDrag.gameId,
    fromIndex: pendingDrag.fromIndex,
    targetColumnIndex: fromTile?.column_index ?? 0,
    targetRow: fromTile?.grid_row ?? 0,
    targetCol: fromTile?.grid_col ?? 0,
  }
  dragPointer.value = dragStart ? { x: dragStart.x, y: dragStart.y } : null
}

const clearPressTimer = () => {
  if (pressTimer !== null) {
    clearTimeout(pressTimer)
    pressTimer = null
  }
}

const captureDragPointer = (event: PointerEvent) => {
  const area = metroAreaRef.value
  if (!area) return
  try {
    area.setPointerCapture(event.pointerId)
    capturedPointerId = event.pointerId
  } catch {
    // Pointer capture is an enhancement; window listeners remain the fallback.
  }
}

const releaseDragPointer = () => {
  const area = metroAreaRef.value
  if (area && capturedPointerId !== null && area.hasPointerCapture(capturedPointerId)) {
    area.releasePointerCapture(capturedPointerId)
  }
  capturedPointerId = null
}

// 列落点：targetIndex 为指针所在列（换位目标），length 表示末尾区。
const isColumnInsertionBefore = (groupIndex: number) =>
  columnDrag.value !== null && columnDrag.value.targetIndex === groupIndex
const isColumnInsertionAtEnd = computed(() =>
  columnDrag.value !== null && columnDrag.value.targetIndex === visibleGroups.value.length,
)

const draggedTile = computed(() => props.tiles.find((tile) => tile.game_id === dragState.value?.gameId) ?? null)

// 拖拽预览：被拖磁贴从布局中抽出，由 ghost 跟随光标；目标格高亮，落点时再写入坐标。
const displayTiles = computed(() => {
  if (!dragState.value) return props.tiles
  return props.tiles.filter((tile) => tile.game_id !== dragState.value?.gameId)
})

const layoutGroups = computed(() =>
  layoutStartScreenTiles(displayTiles.value, props.columns.length, false),
)
const visibleGroups = computed(() => {
  const groups = layoutGroups.value
  if (!props.isEditing) return groups.filter((group) => group.slots.length > 0)
  if (props.tiles.length === 0 && props.columns.length === 0) return []
  return groups
})
const tileSpan = (size: StartScreenTileSize) => TILE_SPANS[size]
// EntranceThemeTransition 复刻（Win8 按列入场）：磁贴从其最终位置右下方约 10px 处
// 上浮 + 淡入到原位，位移克制（10px 量级，无大滑入无缩放）。同一列的磁贴整块
// 同时启动，列与列从左到右错峰（120ms），列标题随本列一起进。
const groupEnterDelay = (groupIndex: number) => `${groupIndex * 120}ms`
const tileEnterDelay = (groupIndex: number, _slotIndex: number) => groupEnterDelay(groupIndex)
const totalTiles = computed(() =>
  visibleGroups.value.reduce((count, group) => count + group.slots.length, 0),
)
// 退场反向收拢：列从右到左整列飞出，同列同时退。
const tileLeaveDelay = (groupIndex: number, _slotIndex: number) => {
  const maxGroup = visibleGroups.value.length - 1
  return `${(maxGroup - groupIndex) * 120}ms`
}
// 组宽按磁贴实际占用收缩（上限 12 列）：磁贴少时网格紧凑，不撑满一屏空白；
// 至少留 2 列兜底（编辑模式空组也有可拖入的区域）。
const groupCols = (group: PackedStartScreenGroup) => {
  const needed = group.slots.reduce(
    (max, slot) => Math.max(max, slot.col + tileSpan(slot.tile.tile_size).cols),
    0,
  )
  return Math.min(START_SCREEN_FREE_COLS, Math.max(needed, 2))
}
const groupCells = (group: PackedStartScreenGroup) => {
  // 编辑态固定 START_SCREEN_GROUP_MAX_ROWS 行 × 实际占用列（下限 2 列）：
  // 1080p 下整组高度即屏幕可视高度，无需底部追加条，行数也不再增长。
  const rows = START_SCREEN_GROUP_MAX_ROWS
  const cols = groupCols(group)
  const cells: Array<{ row: number; col: number }> = []
  for (let row = 0; row < rows; row += 1) {
    for (let col = 0; col < cols; col += 1) {
      cells.push({ row, col })
    }
  }
  return cells
}
const newColumnIndex = computed(() => {
  const maxTileColumn = props.tiles.reduce(
    (max, tile) => Math.max(max, Number.isFinite(tile.column_index) ? tile.column_index : 0),
    -1,
  )
  return Math.max(props.columns.length, maxTileColumn + 1)
})

const isNewColumnTarget = computed(() =>
  Boolean(dragState.value && dragState.value.targetColumnIndex === newColumnIndex.value),
)

const isDraggedTile = (tile: StartScreenTile) => dragState.value?.gameId === tile.game_id

const dropTargetRect = (columnIndex: number) => {
  const state = dragState.value
  const tile = draggedTile.value
  if (!state || !tile || state.targetColumnIndex !== columnIndex) return null
  const span = tileSpan(tile.tile_size)
  return {
    row: state.targetRow,
    col: state.targetCol,
    rows: span.rows,
    cols: span.cols,
  }
}

const dropTargetStyle = (columnIndex: number) => {
  const target = dropTargetRect(columnIndex)
  if (!target) return undefined
  return {
    gridColumnStart: target.col + 1,
    gridColumnEnd: target.col + 1 + target.cols,
    gridRowStart: target.row + 1,
    gridRowEnd: target.row + 1 + target.rows,
  }
}

const isDropTarget = (columnIndex: number, row: number, col: number) =>
  Boolean(
    dragState.value &&
    dragState.value.targetColumnIndex === columnIndex &&
    dragState.value.targetRow === row &&
    dragState.value.targetCol === col,
  )

const columnHasTiles = (columnIndex: number) =>
  props.tiles.some((tile) => (Number.isFinite(tile.column_index) ? tile.column_index : 0) === columnIndex)

const columnNameOf = (index: number) => {
  const name = props.columns[index]?.name?.trim()
  return name || `组 ${index + 1}`
}

const handleRenameColumn = (index: number, event: Event) => {
  const target = event.target as HTMLInputElement
  emit('renameColumn', index, target.value)
}

const handleAddColumn = () => {
  emit('addColumn')
}

const handleClose = () => {
  if (launching.value) return
  if (dragState.value || columnDrag.value) {
    endDrag()
    return
  }
  // 编辑中禁用空白处/ESC 退出，避免误操作丢掉编辑现场；只能通过"取消/保存"离开。
  if (props.isEditing) return
  emit('close')
}

// 点击磁贴启动：磁贴留在原位翻到 90°，其他磁贴渐隐；随后同一块磁贴带着
// 游戏截图一边转正一边展开到全屏，作为程序首屏，最后淡出交给详情页。
// 全程没有额外的深色启动层，所以不会出现黑框。
interface LaunchState {
  title: string
  initial: string
  image: string
  color: string
  focusX: number
  focusY: number
  rect: { x: number; y: number; width: number; height: number }
}

const launch = ref<LaunchState | null>(null)
const launching = ref(false)
const launchHostEl = ref<HTMLElement | null>(null)
const launchTileEl = ref<HTMLElement | null>(null)
const launchTitleEl = ref<HTMLElement | null>(null)
const launchLoadingEl = ref<HTMLElement | null>(null)
let launchAnimations: Animation[] = []
let launchRunId = 0
let skipOverlayLeave = false

const prefersReducedMotion = () =>
  typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches

// 首屏铺满后刻意停留 2s，展示“正在加载...”，给详情页留出加载时间。
const LAUNCH_HOLD_MS = 2000

const launchTileStyle = computed(() =>
  launch.value
    ? {
      left: `${launch.value.rect.x}px`,
      top: `${launch.value.rect.y}px`,
      width: `${launch.value.rect.width}px`,
      height: `${launch.value.rect.height}px`,
      // 有截图时不要先铺色块；图片加载期间露出开始屏幕背景即可。
      backgroundColor: launch.value.image ? 'transparent' : launch.value.color,
    }
    : undefined,
)
const launchFocusStyle = computed(() => ({
  objectPosition: `${launch.value?.focusX ?? 50}% ${launch.value?.focusY ?? 50}%`,
}))

const resetLaunch = () => {
  launchRunId += 1
  for (const animation of launchAnimations) {
    try {
      animation.cancel()
    } catch {
      // ignore
    }
  }
  launchAnimations = []
  launch.value = null
  launching.value = false
}

const navigateToGameDetail = (publicId: string) => {
  // 开始屏幕是全局覆盖层：覆盖在游戏库上时保留筛选上下文，覆盖在其他页面上时统一回游戏库。
  const currentRoute = router.currentRoute.value
  const returnTo = currentRoute.name === 'games' ? currentRoute.fullPath : '/games'
  void router.push({
    name: 'game-detail',
    params: { publicId },
    query: { [GAME_DETAIL_RETURN_QUERY]: returnTo },
  })
}

const finishLaunchNow = (publicId: string) => {
  skipOverlayLeave = true
  emit('close')
  navigateToGameDetail(publicId)
  resetLaunch()
}

const startLaunch = (
  tile: StartScreenTile,
  tileIndex: number,
  publicId: string,
  rect: DOMRect,
) => {
  // 首屏按原图宽度请求 WebP 展示版；原文件保持留档，不覆盖。
  // 翻转首帧仍先用磁贴已缓存的 640，避免展示版转码/解码慢导致启动层透明。
  const previewImage = withAssetWidth(tile.image_path, 640)
  const fullImage = withOriginalWebp(tile.image_path)
  launching.value = true
  const token = ++launchRunId
  launch.value = {
    title: tile.title,
    initial: tile.title.trim().charAt(0).toUpperCase() || '?',
    image: previewImage || fullImage,
    color: metroTileColor(tileIndex),
    focusX: tile.focus_x,
    focusY: tile.focus_y,
    rect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height },
  }
  if (fullImage && fullImage !== previewImage) {
    const preloader = new Image()
    preloader.onload = () => {
      if (token !== launchRunId || !launch.value) return
      launch.value = { ...launch.value, image: fullImage }
    }
    preloader.src = fullImage
  }

  void nextTick(() => {
    const tileEl = launchTileEl.value
    if (!tileEl) {
      finishLaunchNow(publicId)
      return
    }
    if (prefersReducedMotion()) {
      finishLaunchNow(publicId)
      return
    }

    // 等两帧让启动层先真正画出来，再启动 WAAPI；避免 Edge 偶发把首帧一起吞掉。
    window.requestAnimationFrame(() => {
      window.requestAnimationFrame(() => {
        if (token !== launchRunId) return
        const tileEl = launchTileEl.value
        const titleEl = launchTitleEl.value
        const loadingEl = launchLoadingEl.value
        if (!tileEl) {
          finishLaunchNow(publicId)
          return
        }

        // 0–160ms：磁贴原地翻到 90°，只翻不移动，背景由开始屏幕本身兜住。
        const flipAnim = tileEl.animate(
      [
        { transform: 'rotateY(0deg) scale(1)' },
        { transform: 'rotateY(90deg) scale(1.18)' },
      ],
      { duration: 160, easing: 'ease-out', fill: 'both' },
    )
    // 160–400ms：同一块磁贴带着截图像程序首屏一样转正并铺满屏幕。
    const growAnim = tileEl.animate(
      [
        {
          left: `${rect.x}px`,
          top: `${rect.y}px`,
          width: `${rect.width}px`,
          height: `${rect.height}px`,
          transform: 'rotateY(90deg)',
        },
        {
          left: '0px',
          top: '0px',
          width: `${window.innerWidth}px`,
          height: `${window.innerHeight}px`,
          transform: 'rotateY(0deg)',
        },
      ],
      { duration: 240, delay: 160, easing: 'ease-out', fill: 'forwards' },
    )
    const tileLabel = tileEl.querySelector<HTMLElement>('.start-screen-launch-tile__label')
    const tileLabelAnim = tileLabel?.animate(
      [{ opacity: 1 }, { opacity: 0 }],
      { duration: 80, delay: 80, easing: 'linear', fill: 'both' },
    )
    const titleAnim = titleEl?.animate(
      [
        { opacity: 0, transform: 'translateY(12px)' },
        { opacity: 1, transform: 'translateY(0)' },
      ],
      { duration: 240, delay: 160, easing: 'ease-out', fill: 'both' },
    )
    const loadingAnim = loadingEl?.animate(
      [{ opacity: 0 }, { opacity: 1 }],
      { duration: 150, delay: 160, easing: 'ease-out', fill: 'both' },
    )
    // 顶部“开始/Admin”也一起渐隐；入场 WAAPI 带 fill:both，CSS class 会被它盖住，
    // 所以这里用一条更晚创建的动画显式接管。
    const headerEl = wrapperRef.value?.querySelector<HTMLElement>('.start-screen__header')
    const headerAnim = headerEl?.animate(
      [{ opacity: 1 }, { opacity: 0 }],
      { duration: 160, easing: 'ease-out', fill: 'both' },
    )
    launchAnimations.push(flipAnim, growAnim)
    if (tileLabelAnim) launchAnimations.push(tileLabelAnim)
    if (titleAnim) launchAnimations.push(titleAnim)
    if (loadingAnim) launchAnimations.push(loadingAnim)
    if (headerAnim) launchAnimations.push(headerAnim)

    void flipAnim.finished
      .then(() => {
        if (token !== launchRunId) return
        navigateToGameDetail(publicId)
        return growAnim.finished
      })
      .then(async () => {
        if (token !== launchRunId) return
        // 故意停留：首屏 + “正在加载...”等待详情页，不让它一闪而过。
        await new Promise<void>((resolve) => {
          window.setTimeout(resolve, LAUNCH_HOLD_MS)
        })
        if (token !== launchRunId) return
        // 首屏铺满后开始屏才退场，避免四周提前露出详情页。
        skipOverlayLeave = true
        emit('close')
        const hostEl = launchHostEl.value
        if (!hostEl) {
          resetLaunch()
          return
        }
        const fade = hostEl.animate(
          [{ opacity: 1 }, { opacity: 0 }],
          { duration: 160, easing: 'ease-out', fill: 'both' },
        )
        launchAnimations.push(fade)
        return fade.finished
      })
      .then(() => {
        if (token === launchRunId) resetLaunch()
      })
      .catch(() => {
        if (token !== launchRunId) return
        skipOverlayLeave = true
        emit('close')
        navigateToGameDetail(publicId)
        resetLaunch()
      })
      })
    })
  })
}

// 点击磁贴 = 进入应用：原地翻转 + 同一块磁贴带截图展开成程序首屏，随后淡出到详情页。
const handleTileSelect = (publicId: string, rect?: DOMRect) => {
  if (launching.value) return
  const tileIndex = props.tiles.findIndex((item) => item.public_id === publicId)
  const tile = props.tiles[tileIndex]
  if (!tile) return
  if (!rect || prefersReducedMotion()) {
    finishLaunchNow(publicId)
    return
  }
  startLaunch(tile, tileIndex, publicId, rect)
}

const handleBrowseGames = () => {
  emit('close')
  router.push({ name: 'games' })
}

const handleSelectImage = async (gameId: number) => {
  const request = selectorDetailRequests.begin()
  const tile = props.tiles.find((item) => item.game_id === gameId)
  if (!tile) return
  selectorGameId.value = gameId
  selectorImage.value = tile.image_path || ''
  selectorFocusX.value = tile.focus_x
  selectorFocusY.value = tile.focus_y
  selectorFlipImages.value = tile.flip_images ?? []
  selectorCandidates.value = []
  imageSelectorVisible.value = true
  if (!tile.public_id) return
  try {
    const detail = await gamesService.getGameDetail(tile.public_id)
    if (!request.isCurrent()) return
    const unique = (items: Array<{ path: string }>) =>
      Array.from(new Set(items.map((item) => item.path).filter(Boolean)))
    // 竖版封面（3:4）在方形/宽磁贴上裁切过狠，不作为磁贴候选；横幅与截图（16:9）才适合。
    selectorCandidates.value = [
      { type: 'banner', label: '横幅', items: unique(detail.banners) },
      { type: 'screenshot', label: '截图', items: unique(detail.screenshots) },
    ]
  } catch {
    // 拉取素材失败时仍可保留当前磁贴图，弹窗已打开。
  }
}

const handleImageConfirm = (imagePath: string, focusX: number, focusY: number, flipImages: string[]) => {
  if (selectorGameId.value === null) return
  emit('applyImage', selectorGameId.value, imagePath, focusX, focusY, flipImages)
  imageSelectorVisible.value = false
  selectorGameId.value = null
}

/* Win8 组横排：滚轮横向翻组 */
const handleWheel = (event: WheelEvent) => {
  const area = metroAreaRef.value
  if (!area) return
  area.scrollLeft += event.deltaY
}

const onTilePointerDown = (index: number, event: PointerEvent) => {
  if (!props.isEditing) return
  const tile = props.tiles[index]
  if (!tile) return
  if ((event.target as HTMLElement).closest('.metro-tile__action')) return
  captureDragPointer(event)
  pendingDrag = { gameId: tile.game_id, fromIndex: index }
  dragStart = { x: event.clientX, y: event.clientY }
  // 编辑态双通道：长按拿起（PRESS_DRAG_DELAY）或移动超 6px。
  pressTimer = window.setTimeout(() => {
    pressTimer = null
    beginTileDrag()
  }, PRESS_DRAG_DELAY)
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
  window.addEventListener('pointercancel', onWindowPointerCancel)
}

const onColumnHeaderPointerDown = (columnIndex: number, event: PointerEvent) => {
  if (!props.isEditing) return
  if ((event.target as HTMLElement).closest('.start-screen__group-name-input, .start-screen__group-remove')) return
  captureDragPointer(event)
  pendingColumnDrag = columnIndex
  dragStart = { x: event.clientX, y: event.clientY }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
  window.addEventListener('pointercancel', onWindowPointerCancel)
}

const onWindowPointerMove = (event: PointerEvent) => {
  if (!dragStart) return
  if (pendingColumnDrag !== null) {
    if (!columnDrag.value && Math.hypot(event.clientX - dragStart.x, event.clientY - dragStart.y) < 6) {
      return
    }
    if (!columnDrag.value) {
      columnDrag.value = {
        fromIndex: pendingColumnDrag,
        targetIndex: pendingColumnDrag,
      }
    }
    dragPointer.value = { x: event.clientX, y: event.clientY }
    updateColumnDragTarget(event.clientX)
    updateEdgeScroll(event.clientX)
    return
  }
  if (!pendingDrag) return
  if (!dragState.value && Math.hypot(event.clientX - dragStart.x, event.clientY - dragStart.y) < 6) {
    return
  }
  clearPressTimer()
  if (!dragState.value) {
    beginTileDrag()
  }
  dragPointer.value = { x: event.clientX, y: event.clientY }
  updateDragTarget(event.clientX, event.clientY)
  updateEdgeScroll(event.clientX)
}

// 列落点：换位语义——指针所在列即目标列（拖到哪列 = 与哪列换位）。
// 中点分割会有右移相邻死区：插到"下一列之前"换算后等于原位，导致
// 组1 拖到组2 无反应。改用 rect 包含判定，任意相邻/隔位方向都成立。
const updateColumnDragTarget = (x: number) => {
  if (columnDrag.value === null) return
  const area = metroAreaRef.value
  if (!area) return
  const groups = Array.from(area.querySelectorAll<HTMLElement>('.start-screen__group'))
  let target = groups.length
  for (let i = 0; i < groups.length; i += 1) {
    const rect = groups[i].getBoundingClientRect()
    if (x <= rect.right) {
      target = i
      break
    }
  }
  columnDrag.value.targetIndex = target
}

const setDragTarget = (columnIndex: number, row: number, col: number) => {
  const state = dragState.value
  const dragged = draggedTile.value
  if (!state || !dragged) return
  const target = findStartScreenDropTarget(
    props.tiles,
    state.gameId,
    columnIndex,
    row,
    col,
    dragged.tile_size,
  )
  if (
    state.targetColumnIndex === target.columnIndex &&
    state.targetRow === target.row &&
    state.targetCol === target.col
  ) {
    return
  }
  // 用新对象替换状态，确保预览框和松手落位读取同一个最新快照。
  dragState.value = {
    ...state,
    targetColumnIndex: target.columnIndex,
    targetRow: target.row,
    targetCol: target.col,
  }
}

const pointInRect = (x: number, y: number, rect: DOMRect) =>
  x >= rect.left && x <= rect.right && y >= rect.top && y <= rect.bottom

// 网格单元换算步长与间隙：--start-cell 是 clamp() 表达式，getComputedStyle 只会返回未求值的
// token 串（parseFloat 得 NaN），不能作为单元尺寸来源；组宽随磁贴占用收缩，
// 列数从内联的 --start-group-cols（纯数字）读取，按 像素宽 = cols×cell + (cols-1)×gap 反推。
const readGridMetrics = (grid: HTMLElement, rect: DOMRect): { step: number; gap: number } | null => {
  if (rect.width <= 0 || rect.height <= 0) return null
  const computed = getComputedStyle(grid)
  const gapValue = parseFloat(computed.gap)
  const gap = Number.isFinite(gapValue) && gapValue > 0 ? gapValue : 0
  const colsValue = parseFloat(computed.getPropertyValue('--start-group-cols'))
  const cols = Number.isFinite(colsValue) && colsValue > 0 ? colsValue : START_SCREEN_FREE_COLS
  const cell = (rect.width - gap * (cols - 1)) / cols
  if (!Number.isFinite(cell) || cell <= 0) return null
  return { step: cell + gap, gap }
}

// ghost 以指针为中心悬浮（CSS translate(-50%,-50%)），落点换算必须以磁贴顶左为准：
// 指针坐标减去磁贴像素半宽/半高（磁贴宽 = span.cols×step - gap），松手后磁贴中心
// 落在指针所在格附近，所见即所得——否则大磁贴会比 ghost 偏右下半个磁贴。
const adjustForDragCenter = (x: number, y: number, step: number, gap: number): { x: number; y: number } => {
  const tile = draggedTile.value
  if (!tile) return { x, y }
  const span = TILE_SPANS[tile.tile_size]
  return {
    x: x - (span.cols * step - gap) / 2,
    y: y - (span.rows * step - gap) / 2,
  }
}

// 落点 = 网格几何换算：指针坐标 → (row, col)，不依赖 DOM 元素命中——
// 磁贴 slot 之外的空位没有 cell 元素，elementFromPoint 会在空位冻结落点
// （框停在上一个扫过的磁贴上）。读取组网格 rect + 单元尺寸 + gap 数学换算，
// 空位同样可命中。
const updateDragTarget = (x: number, y: number) => {
  if (!dragState.value || !draggedTile.value) return
  const area = metroAreaRef.value
  if (!area) return
  const grids = area.querySelectorAll<HTMLElement>('.start-screen__group-grid')
  for (const grid of grids) {
    const rect = grid.getBoundingClientRect()
    if (!pointInRect(x, y, rect)) continue
    const group = grid.closest<HTMLElement>('.start-screen__group')
    const rawColumn = group?.dataset.columnIndex
    const columnIndex = Number(rawColumn)
    if (!Number.isInteger(columnIndex) || columnIndex < 0) continue
    const metrics = readGridMetrics(grid, rect)
    if (metrics === null) continue
    const aim = adjustForDragCenter(x, y, metrics.step, metrics.gap)
    // 磁贴顶左钳在网格范围内（靠近边界时贴边放置，不落到网格外）
    const aimX = Math.min(rect.right, Math.max(rect.left, aim.x))
    const aimY = Math.min(rect.bottom, Math.max(rect.top, aim.y))
    const col = Math.min(START_SCREEN_FREE_COLS - 1, Math.max(0, Math.floor((aimX - rect.left) / metrics.step)))
    const row = Math.max(0, Math.floor((aimY - rect.top) / metrics.step))
    setDragTarget(columnIndex, row, col)
    return
  }

  // 网格之外的追加区也必须更新目标，否则拖到组间空隙时会冻结上一次落点。
  const appendZones = area.querySelectorAll<HTMLElement>(
    '.start-screen__group-append-col, .start-screen__new-column',
  )
  for (const zone of appendZones) {
    if (!pointInRect(x, y, zone.getBoundingClientRect())) continue
    const columnIndex = Number(zone.dataset.columnIndex)
    const row = Number(zone.dataset.row)
    const col = Number(zone.dataset.col)
    if (Number.isInteger(columnIndex) && Number.isInteger(row) && Number.isInteger(col)) {
      setDragTarget(columnIndex, row, col)
    }
    return
  }

  // 组间距、标题区和追加区之间的窄缝没有网格元素：取距离指针最近的网格，
  // 将指针钳到网格边界后继续解析，避免落点停在旧位置或生成越界坐标。
  let nearest: { grid: HTMLElement; rect: DOMRect; distance: number } | null = null
  for (const grid of grids) {
    const rect = grid.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) continue
    const dx = x < rect.left ? rect.left - x : x > rect.right ? x - rect.right : 0
    const dy = y < rect.top ? rect.top - y : y > rect.bottom ? y - rect.bottom : 0
    const distance = Math.hypot(dx, dy)
    if (!nearest || distance < nearest.distance) {
      nearest = { grid, rect, distance }
    }
  }
  if (!nearest) return
  const metrics = readGridMetrics(nearest.grid, nearest.rect)
  if (metrics === null) return
  const aim = adjustForDragCenter(x, y, metrics.step, metrics.gap)
  const clampedX = Math.min(nearest.rect.right, Math.max(nearest.rect.left, aim.x))
  const clampedY = Math.min(nearest.rect.bottom, Math.max(nearest.rect.top, aim.y))
  const group = nearest.grid.closest<HTMLElement>('.start-screen__group')
  const columnIndex = Number(group?.dataset.columnIndex)
  if (!Number.isInteger(columnIndex) || columnIndex < 0) return
  const col = Math.min(START_SCREEN_FREE_COLS - 1, Math.max(0, Math.floor((clampedX - nearest.rect.left) / metrics.step)))
  const row = Math.max(0, Math.floor((clampedY - nearest.rect.top) / metrics.step))
  setDragTarget(columnIndex, row, col)
}

const updateEdgeScroll = (x: number) => {
  const area = metroAreaRef.value
  if (!area) return
  const rect = area.getBoundingClientRect()
  const nearLeft = x < rect.left + 70
  const nearRight = x > rect.right - 70
  if (edgeScrollFrame !== null) {
    cancelAnimationFrame(edgeScrollFrame)
    edgeScrollFrame = null
  }
  if (!nearLeft && !nearRight) return
  const step = () => {
    if (!dragState.value && !columnDrag.value) {
      edgeScrollFrame = null
      return
    }
    if (nearLeft) area.scrollLeft -= 14
    if (nearRight) area.scrollLeft += 14
    if (dragState.value && dragPointer.value) {
      updateDragTarget(dragPointer.value.x, dragPointer.value.y)
    }
    edgeScrollFrame = requestAnimationFrame(step)
  }
  edgeScrollFrame = requestAnimationFrame(step)
}

const onWindowPointerUp = () => {
  clearPressTimer()
  if (columnDrag.value) {
    const from = columnDrag.value.fromIndex
    // 换位语义：目标索引 = 指针所在列；末尾空白区 = 与最后一列换位。
    const to = Math.min(columnDrag.value.targetIndex, visibleGroups.value.length - 1)
    if (to !== from) {
      emit('moveColumn', from, to)
    }
    endDrag()
    return
  }
  if (dragState.value) {
    emit(
      'applyPlacement',
      dragState.value.gameId,
      dragState.value.targetColumnIndex,
      dragState.value.targetRow,
      dragState.value.targetCol,
    )
  }
  endDrag()
}

const onWindowPointerCancel = () => {
  endDrag()
}

const endDrag = () => {
  clearPressTimer()
  releaseDragPointer()
  dragState.value = null
  dragPointer.value = null
  columnDrag.value = null
  pendingDrag = null
  pendingColumnDrag = null
  dragStart = null
  if (edgeScrollFrame !== null) {
    cancelAnimationFrame(edgeScrollFrame)
    edgeScrollFrame = null
  }
  window.removeEventListener('pointermove', onWindowPointerMove)
  window.removeEventListener('pointerup', onWindowPointerUp)
  window.removeEventListener('pointercancel', onWindowPointerCancel)
}

// 入场动画与磁贴渲染解耦：磁贴是异步加载的，overlay 的 enter-active 类在加载完成前就可能
// 被 Vue 移除，动画永远赶不上。改为由组件显式控制：tiles 渲染完成后加 --entering 类触发
// 右滑入场，最晚磁贴动画结束后移除。
const entranceActive = ref(false)
let entranceTriggered = false
let entranceTimer: number | null = null

const scheduleEntrance = () => {
  if (entranceTriggered || !props.visible) return
  if (totalTiles.value === 0) return
  entranceTriggered = true
  void nextTick(() => {
    entranceActive.value = true
    playEntrance()
    const longestDelay =
      Math.max(visibleGroups.value.length - 1, 0) * 110 +
      Math.max(totalTiles.value - 1, 0) * 40
    entranceTimer = window.setTimeout(() => {
      entranceActive.value = false
      entranceTimer = null
    }, longestDelay + 400)
  })
}

// 入场动画（WAAPI）：Win8 克制上浮 + 淡入，整列同时动、列与列按
// --start-tile-enter-delay 错峰（同列磁贴与列标题共享同一延迟）
const playEntrance = () => {
  const wrapper = wrapperRef.value
  if (!wrapper || prefersReducedMotion()) return
  const elements = [
    ...Array.from(wrapper.querySelectorAll<HTMLElement>('.start-screen__header')),
    ...Array.from(wrapper.querySelectorAll<HTMLElement>('.start-screen__group-header')),
    ...Array.from(wrapper.querySelectorAll<HTMLElement>('.start-screen__tile-slot')),
  ]
  elements.forEach((el) => {
    const delay = parseFloat(el.style.getPropertyValue('--start-tile-enter-delay')) || 0
    el.animate(
      [
        { opacity: 0, transform: 'translate3d(10px, 10px, 0)' },
        { opacity: 1, transform: 'translate3d(0, 0, 0)' },
      ],
      { duration: 320, delay, easing: 'cubic-bezier(0.2, 0, 0.2, 1)', fill: 'both' },
    )
  })
}

watch(
  () => props.visible,
  (value) => {
    if (value) {
      scheduleEntrance()
    } else {
      entranceActive.value = false
      entranceTriggered = false
      if (entranceTimer !== null) {
        clearTimeout(entranceTimer)
        entranceTimer = null
      }
    }
  },
)

watch(
  () => props.tiles.length,
  () => {
    scheduleEntrance()
  },
)

const onTileEnter = (el: Element) => {
  const element = el as HTMLElement
  // 初次打开由 playEntrance 统一驱动；编辑中新增的磁贴单独播 WAAPI 入场
  if (entranceActive.value) return
  const delay = parseFloat(element.style.getPropertyValue('--start-tile-enter-delay')) || 0
  if (prefersReducedMotion()) return
  element.animate(
    [
      { opacity: 0, transform: 'translate3d(48px, 0, 0)' },
      { opacity: 1, transform: 'translate3d(0, 0, 0)' },
    ],
    { duration: 250, delay, easing: 'cubic-bezier(0, 0, 0.2, 1)', fill: 'both' },
  )
}

const onTileLeave = (el: Element) => {
  const element = el as HTMLElement
  if (prefersReducedMotion()) return
  element.animate(
    [{ opacity: 1 }, { opacity: 0 }],
    { duration: 167, easing: 'cubic-bezier(0.4, 0, 1, 1)', fill: 'both' },
  )
}

// 退场动画（WAAPI）：磁贴向回落 + 淡出（后进先出收拢），标题快速退场；
// 播完后调用 done 让 Vue Transition 移除 DOM。
// 点击磁贴进入游戏的关闭跳过退场动画（启动层已演出，直接切详情页），
// 仅空白处/ESC/回到桌面退出时播放。

const onOverlayLeave = (el: Element, done: () => void) => {
  if (skipOverlayLeave) {
    skipOverlayLeave = false
    done()
    return
  }
  const wrapper = el as HTMLElement
  let longest = 0
  if (!prefersReducedMotion()) {
    const slots = wrapper.querySelectorAll<HTMLElement>('.start-screen__tile-slot')
    slots.forEach((slot) => {
      const delay = parseFloat(slot.style.getPropertyValue('--start-tile-leave-delay')) || 0
      longest = Math.max(longest, delay + 280)
      slot.animate(
        [
          { opacity: 1, transform: 'translate3d(0, 0, 0)' },
          { opacity: 0, transform: 'translate3d(10px, 10px, 0)' },
        ],
        { duration: 280, delay, easing: 'cubic-bezier(0.4, 0, 1, 1)', fill: 'both' },
      )
    })
    const headers = wrapper.querySelectorAll<HTMLElement>('.start-screen__header, .start-screen__group-header')
    headers.forEach((header) => {
      header.animate(
        [
          { opacity: 1, transform: 'translate3d(0, 0, 0)' },
          { opacity: 0, transform: 'translate3d(10px, 10px, 0)' },
        ],
        { duration: 167, easing: 'cubic-bezier(0.4, 0, 1, 1)', fill: 'both' },
      )
    })
  }
  window.setTimeout(done, longest + 30)
}

watch(
  () => props.visible,
  (value) => {
    if (typeof document === 'undefined') return
    document.body.style.overflow = value ? 'hidden' : ''
    if (value) {
      window.setTimeout(() => wrapperRef.value?.focus(), 0)
    }
  },
  { immediate: true },
)

onUnmounted(() => {
  selectorDetailRequests.invalidate()
  endDrag()
  if (entranceTimer !== null) {
    clearTimeout(entranceTimer)
    entranceTimer = null
  }
  resetLaunch()
  if (typeof document !== 'undefined') {
    document.body.style.overflow = ''
  }
})
</script>

<style>
/* 开始屏幕是沉浸式品牌页特例：全屏场景色、Win8 磁贴网格与动效留在组件内，不外溢到全局 token。
   全屏自定义网格（Win8.1/Win10 形态）：组（列）只是顶部标签，磁贴在 12 列无限行的
   自由网格内摆放，组与组垂直堆叠；间距对齐 Win8 的 5px。 */
.start-screen-wrapper {
  position: fixed;
  inset: 0;
  z-index: 1500;
  outline: none;
  /* 不透明基底：与 app 全局底色一致，盖住下层页面；背景图层在其上叠加处理后的 bg */
  background: var(--color-bg-1, #0d1117);
}

/* 开始屏幕（1500）内部会打开裁剪/添加弹窗：Arco modal 默认 1000/1001，
   这里统一提到 1600，保证弹窗盖在开始屏幕之上、全局告警（2000）之下。
   注意只能限定 start-screen-modal（开始屏自己的弹窗），不能全局抬高：
   Arco select 下拉 popup 由内部管理器分配 z-index（默认 1001+），
   全局抬 .arco-modal-container 会把全站弹窗内的下拉压到弹窗底下。 */
.start-screen-modal.arco-modal-container {
  z-index: 1600 !important;
}

/* 点击磁贴的启动层：磁贴原地翻到 90°，随后同一块磁贴带着游戏截图
   一边转正一边展开成程序首屏。没有额外深色底板，所以不会出现黑框。 */
.start-screen-launch-host {
  position: fixed;
  inset: 0;
  z-index: 1700;
  pointer-events: none;
  perspective: 1400px;
}

.start-screen-launch-tile {
  position: absolute;
  z-index: 1;
  display: flex;
  align-items: flex-end;
  padding: 10px;
  overflow: hidden;
  color: #fff;
  transform-origin: 50% 50%;
  will-change: left, top, width, height, transform, opacity;
  font-family: var(--font-family-base);
}

.start-screen-launch-tile__cover {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.start-screen-launch-tile__fallback {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: clamp(48px, 10vw, 120px);
  font-weight: 700;
  opacity: 0.55;
}

.start-screen-launch-tile__label {
  position: relative;
  z-index: 1;
  max-width: 100%;
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  font-size: 15px;
  font-weight: 600;
  line-height: 1.25;
  text-align: left;
  text-shadow:
    0 1px 3px rgba(0, 0, 0, 0.85),
    0 0 2px rgba(0, 0, 0, 0.6);
}

.start-screen-launch-title {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 12%;
  z-index: 2;
  padding: 0 8vw;
  color: #fff;
  font-size: clamp(24px, 4vw, 46px);
  font-weight: 600;
  line-height: 1.15;
  letter-spacing: 0.06em;
  text-align: center;
  text-shadow:
    0 2px 16px rgba(0, 0, 0, 0.8),
    0 0 4px rgba(0, 0, 0, 0.55);
  pointer-events: none;
  opacity: 0;
}

.start-screen-launch-loading {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 6%;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: rgba(255, 255, 255, 0.88);
  font-size: 14px;
  text-shadow: 0 1px 4px rgba(0, 0, 0, 0.75);
  pointer-events: none;
  opacity: 0;
}

.start-screen-scrim {
  position: absolute;
  inset: 0;
  /* 暗色玻璃：60% 遮罩，背景清晰直出但明显压暗，不抢眼；
     文字可读性由磁贴自身阴影/暗色渐变兜底 */
  background: rgba(4, 7, 12, 0.6);
}

.start-screen {
  position: relative;
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 120px;
  color: #fff;
  /* 12 列网格 + Win10 磁贴比例（2x2/2x4/4x4）：单元约 4vw，
     2x2 小磁贴 ≈ Win8 的 125px 量级；组间横向滚动翻屏 */
  --start-cell: clamp(32px, 4vw, 60px);
  --start-gap: 5px;
}

/* 大屏等比放大：2K/4K 下磁贴单元随视口高度缩放（1080p 基准 60px ≈ 5.55vh），
   组结构（10 行×12 列）、页边距、标题与间隙全部随单元等比，
   视觉元素构成不随分辨率变化；视口高度低于 1300px 保持原 4vw 逻辑不变。 */
@media (min-height: 1300px) {
  .start-screen {
    --start-cell: clamp(32px, min(4vw, 5.55vh), 140px);
    --start-gap: calc(var(--start-cell) / 12);
    padding: calc(var(--start-cell) * 2);
  }

  .start-screen__heading {
    font-size: calc(var(--start-cell) * 0.95);
  }
}

.start-screen__header {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 16px;
}

.start-screen__heading {
  margin: 0;
  font-size: clamp(42px, 5vw, 58px);
  font-weight: 700;
  line-height: 1;
  letter-spacing: 0.1em;
}

.start-screen__header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.start-screen__admin-name {
  margin-right: 4px;
  font-size: 24px;
  font-weight: 600;
  line-height: 1;
}

.start-screen__edit-button {
  width: 36px;
  height: 36px;
  padding: 0;
  font-size: 24px;
}

.start-screen__save-error {
  margin: 0 0 12px;
  padding: 8px 12px;
  border-radius: 6px;
  background: rgba(255, 77, 79, 0.16);
  color: #ff7875;
  font-size: 13px;
}

.start-screen__metro {
  flex: 1;
  min-height: 0;
  overflow-x: auto;
  overflow-y: hidden;
  padding: 8px 4px 16px;
  scrollbar-width: thin;
}

.start-screen__groups {
  display: flex;
  flex-direction: row;
  align-items: flex-start;
  gap: 48px;
  width: max-content;
  transition: opacity 160ms ease-out;
}

.start-screen__header {
  transition: opacity 160ms ease-out;
}

/* 启动层接管磁贴后，标题和其他磁贴一起渐隐，背景继续留在后面。 */
.start-screen-wrapper.is-launching .start-screen__header,
.start-screen-wrapper.is-launching .start-screen__groups,
.start-screen-wrapper.is-launching .start-screen__desktop-hint {
  opacity: 0;
  pointer-events: none;
}

.start-screen__desktop-hint {
  transition: opacity 160ms ease-out;
}

.start-screen__group {
  display: flex;
  flex-direction: column;
  gap: 10px;
  position: relative;
}

/* 整列重排插入位：高亮"插入到该列之前" */
.start-screen__group.is-column-insertion::before {
  content: '';
  position: absolute;
  top: -2px;
  bottom: -2px;
  left: -7px;
  width: 3px;
  border-radius: 2px;
  background: rgb(var(--primary-6));
  box-shadow: 0 0 8px rgba(var(--primary-6), 0.7);
}

/* 列拖拽手柄：深色小圆钮，位于列名左侧 */
.start-screen__group-drag {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  flex-shrink: 0;
  border: none;
  border-radius: 50%;
  cursor: grab;
  color: rgba(255, 255, 255, 0.85);
  background: rgba(0, 0, 0, 0.42);
}

.start-screen__group-drag:active {
  cursor: grabbing;
}

.start-screen__group-drag:hover {
  background: rgba(0, 0, 0, 0.7);
}

/* 列拖拽 ghost：跟手小标签 */
.start-screen__column-ghost {
  position: fixed;
  z-index: 1700;
  transform: translate(-50%, -120%);
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 600;
  color: #fff;
  background: rgba(0, 0, 0, 0.72);
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.45);
  pointer-events: none;
  white-space: nowrap;
}

.start-screen__group-grid-row {
  display: flex;
  align-items: flex-start;
  gap: var(--start-gap);
}

.start-screen__group-grid {
  display: grid;
  /* 组宽按磁贴实际占用收缩（--start-group-cols，上限 12），磁贴少时紧凑排列 */
  grid-template-columns: repeat(var(--start-group-cols, 12), var(--start-cell));
  grid-auto-rows: var(--start-cell);
  gap: var(--start-gap);
  position: relative;
  width: max-content;
}

.start-screen__group-header {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.start-screen__group-name {
  flex: 1;
  min-width: 0;
  font-size: 14px;
  font-weight: 600;
  color: rgba(255, 255, 255, 0.78);
  text-shadow: 0 1px 3px rgba(0, 0, 0, 0.55);
  white-space: nowrap;
}

.start-screen__group-name-input {
  flex: 1;
  min-width: 0;
  box-sizing: border-box;
  padding: 6px 10px;
  border: 1px solid rgba(255, 255, 255, 0.35);
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.08);
  color: #fff;
  font-size: 14px;
  font-weight: 600;
  outline: none;
}

.start-screen__group-remove {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border-radius: 6px;
}

.start-screen__group-name-input:focus {
  border-color: rgba(255, 255, 255, 0.75);
  background: rgba(255, 255, 255, 0.14);
}

.start-screen__group-tiles {
  display: contents;
}

.start-screen__drop-cell {
  position: relative;
  z-index: 0;
  min-width: 0;
  min-height: 0;
  border: 1px dashed rgba(255, 255, 255, 0.16);
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.04);
  transition: background 120ms ease, border-color 120ms ease, box-shadow 120ms ease;
}

.start-screen__drop-target {
  position: relative;
  z-index: 2;
  min-width: 0;
  min-height: 0;
  box-sizing: border-box;
  border: 3px solid rgba(255, 255, 255, 0.82);
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.12);
  box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.35), 0 0 12px rgba(255, 255, 255, 0.22);
  pointer-events: none;
}

/* 组尾横向追加条：承接网格右侧（新列）的拖放，拖入后组宽自动扩展 */
.start-screen__group-append-col {
  display: flex;
  align-items: center;
  justify-content: center;
  width: var(--start-cell);
  height: calc(var(--start-cell) * var(--start-group-rows, 1) + var(--start-gap) * (var(--start-group-rows, 1) - 1));
  box-sizing: border-box;
  border: 2px dashed rgba(255, 255, 255, 0.22);
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.03);
  color: rgba(255, 255, 255, 0.42);
  cursor: pointer;
  transition: background 120ms ease, border-color 120ms ease, color 120ms ease;
}

.start-screen__group-append-col:hover {
  border-color: rgba(255, 255, 255, 0.6);
  color: rgba(255, 255, 255, 0.85);
}

.start-screen__group-append-col.start-screen__group-append--target {
  border-color: rgba(255, 255, 255, 0.85);
  background: rgba(255, 255, 255, 0.16);
  color: #fff;
}

.start-screen__new-column {
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: center;
  gap: 10px;
  width: calc(var(--start-cell) * 12 + var(--start-gap) * 11);
  min-height: 72px;
  border: 2px dashed rgba(255, 255, 255, 0.42);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.05);
  color: rgba(255, 255, 255, 0.72);
  cursor: pointer;
  font-size: 14px;
  transition: background 120ms ease, border-color 120ms ease, color 120ms ease, box-shadow 120ms ease;
}

.start-screen__new-column:hover,
.start-screen__new-column--target {
  border-color: rgba(255, 255, 255, 0.9);
  background: rgba(255, 255, 255, 0.14);
  color: #fff;
  box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.45);
}

.start-screen__new-column .arco-icon {
  font-size: 28px;
}

.start-screen__tile-slot {
  position: relative;
  z-index: 1;
  min-width: 0;
  min-height: 0;
  /* EntranceThemeTransition：统一水平偏移 + 淡入，布局位置本身不参与动画。 */
  transition:
    opacity 250ms cubic-bezier(0, 0, 0.2, 1),
    transform 250ms cubic-bezier(0, 0, 0.2, 1);
}

.start-screen__tile-slot--dragging {
  opacity: 0;
  pointer-events: none;
}

.start-screen__tile-slot--target {
  outline: 3px solid rgba(255, 255, 255, 0.7);
  outline-offset: 2px;
  border-radius: 6px;
}

.start-screen__metro.is-editing .start-screen__tile-slot {
  /* 编辑拖拽时禁止触摸滚动，pointer 事件接管 */
  touch-action: none;
}

.start-screen__drag-ghost {
  position: fixed;
  z-index: 2000;
  pointer-events: none;
  transform: translate(-50%, -50%) scale(1.05);
  filter: drop-shadow(0 14px 28px rgba(0, 0, 0, 0.55));
  opacity: 0.92;
}

.start-screen__drag-ghost--small {
  width: calc(var(--start-cell) * 2 + var(--start-gap));
  height: calc(var(--start-cell) * 2 + var(--start-gap));
}

.start-screen__drag-ghost--wide {
  width: calc(var(--start-cell) * 4 + var(--start-gap) * 3);
  height: calc(var(--start-cell) * 2 + var(--start-gap));
}

.start-screen__drag-ghost--large {
  width: calc(var(--start-cell) * 4 + var(--start-gap) * 3);
  height: calc(var(--start-cell) * 4 + var(--start-gap) * 3);
}

/* 编辑增删磁贴：入场/退场已由 WAAPI（onTileEnter/onTileLeave）驱动，
   只保留 leave 时的绝对定位（防止磁贴离场时周围布局跳动） */
.metro-tile-leave-active {
  position: absolute;
}

.start-screen__state {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  color: rgba(255, 255, 255, 0.75);
  font-size: 15px;
}

.start-screen__state .arco-icon {
  font-size: 42px;
  opacity: 0.7;
}

.start-screen__state p {
  margin: 0;
}

.start-screen__desktop-hint {
  display: flex;
  align-items: center;
  gap: 8px;
  align-self: flex-end;
  padding: 8px 12px;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  opacity: 0.55;
  transition: opacity 120ms ease, background 120ms ease;
}

.start-screen__desktop-hint:hover {
  opacity: 1;
  background: rgba(255, 255, 255, 0.08);
}

.start-screen-overlay-enter-active {
  /* 微软文档明确没有 enterPage；外层只负责桌面遮罩的淡入。 */
  transition: opacity 250ms cubic-bezier(0, 0, 0.2, 1);
}

.start-screen-overlay-enter-from {
  opacity: 0;
}

.start-screen-overlay-leave-active {
  /* 退场由内容层动画演出（磁贴右飞、背景渐暗、标题移出），
     外层不整体淡出——否则 167ms 全透明会盖住磁贴的飞出动画。 */
  transition: none;
}

.start-screen-scrim {
  /* 背景层比磁贴层更快定色：前 200ms 完成淡入 */
  transition: opacity 200ms ease;
}

.start-screen-overlay-enter-from .start-screen-scrim {
  opacity: 0;
}

.start-screen-overlay-leave-active .start-screen-scrim {
  opacity: 0;
}

/* 入场/退场/编辑增删动效已全部由 WAAPI 驱动（playEntrance / onOverlayLeave /
   onTileEnter / onTileLeave），此处只保留 overlay 与 scrim 的简单淡入淡出。 */

/* 性能/偏好容错：系统要求减少动效时直接瞬显。 */
@media (prefers-reduced-motion: reduce) {
  .start-screen-overlay-enter-active,
  .start-screen-overlay-leave-active,
  .start-screen-scrim {
    transition: none !important;
  }

  .start-screen-overlay-enter-from,
  .start-screen-overlay-leave-to {
    opacity: 1;
  }
}

@media (max-width: 768px) {
  .start-screen {
    padding: 28px 20px 20px;
  }

  .start-screen__heading {
    font-size: 34px;
  }
}
</style>
