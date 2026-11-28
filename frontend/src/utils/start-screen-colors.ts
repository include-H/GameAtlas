// Win8 Metro 24 色磁贴配色：开始屏幕是沉浸式品牌页特例，色板留在组件外部共享，
// 由磁贴本体和点击后的启动层复用，保证翻转首帧颜色一致。
const METRO_TILE_COLORS = [
  '#16a085', '#27ae60', '#2980b9', '#8e44ad',
  '#2c3e50', '#f39c12', '#d35400', '#c0392b',
  '#7f8c8d', '#1abc9c', '#3498db', '#9b59b6',
  '#e74c3c', '#f1c40f', '#e67e22', '#00bcd4',
  '#009688', '#4caf50', '#ff9800', '#795548',
  '#607d8b', '#ff5722', '#673ab7', '#3f51b5',
]

export function metroTileColor(index: number): string {
  const normalized = Number.isFinite(index) ? Math.trunc(index) : 0
  const wrapped = ((normalized % METRO_TILE_COLORS.length) + METRO_TILE_COLORS.length) % METRO_TILE_COLORS.length
  return METRO_TILE_COLORS[wrapped]
}
