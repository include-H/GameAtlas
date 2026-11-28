export function resolveAssetUrl(path?: string | null): string {
  if (!path) return ''
  return path
}

const ASSET_WIDTH_QUERY_PATTERN = /([?&])w=[^&]*/

const replaceAssetWidthQuery = (path: string, value: string): string => {
  if (ASSET_WIDTH_QUERY_PATTERN.test(path)) {
    return path.replace(ASSET_WIDTH_QUERY_PATTERN, `$1w=${value}`)
  }
  const separator = path.includes('?') ? '&' : '?'
  return `${path}${separator}w=${value}`
}

// 请求后端按宽度生成的 WebP 变体（懒生成、永久缓存）。
// 非 /assets 路径原样返回，避免给外部 URL 或 data URI 拼参数。
// 重复调用时替换已有 w 参数，避免出现两个 w（例如先取 960 再被卡片改成 480）。
export function withAssetWidth(path?: string | null, width?: number): string {
  if (!path || !width || width <= 0) return path || ''
  if (!path.startsWith('/assets/')) return path
  return replaceAssetWidthQuery(path, String(width))
}

// 按原图宽度请求 WebP 展示版；原文件仍保留为留档，不会被覆盖。
export function withOriginalWebp(path?: string | null): string {
  if (!path) return ''
  if (!path.startsWith('/assets/')) return path
  return replaceAssetWidthQuery(path, 'orig')
}
