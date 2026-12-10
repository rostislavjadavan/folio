import type { DocumentTreeItem } from '@/api/client'

export interface RankedPageCandidate {
  item: DocumentTreeItem
  path: string
}

export function getDocumentPath(
  docId: string,
  byId: Map<string, DocumentTreeItem>,
): string {
  const parts: string[] = []
  let cur = byId.get(docId)
  let guard = 0
  while (cur?.parentId && guard < 32) {
    const parent = byId.get(cur.parentId)
    if (!parent) break
    parts.unshift(parent.title || 'Untitled')
    cur = parent
    guard++
  }
  return parts.join(' / ')
}

function scoreTitleMatch(
  titleLower: string,
  normalizedQuery: string,
  terms: string[],
): number {
  if (!normalizedQuery) return 4
  if (titleLower === normalizedQuery) return 0
  if (titleLower.startsWith(normalizedQuery)) return 1
  if (titleLower.includes(normalizedQuery)) return 2
  if (terms.every((t) => titleLower.includes(t))) return 3
  return 4
}

export function filterAndRankPages(
  treeItems: DocumentTreeItem[],
  byId: Map<string, DocumentTreeItem>,
  query: string,
  excludeDocId?: string,
): RankedPageCandidate[] {
  const normalized = query.trim().toLowerCase()
  const terms = normalized.split(/\s+/).filter(Boolean)

  return treeItems
    .filter((item) => item.id !== excludeDocId)
    .map((item) => {
      const path = getDocumentPath(item.id, byId)
      const titleLower = (item.title || '').trim().toLowerCase()
      const searchKey = `${titleLower} ${path.toLowerCase()}`
      return { item, path, titleLower, searchKey }
    })
    .filter(({ searchKey }) => terms.every((t) => searchKey.includes(t)))
    .sort((a, b) => {
      if (normalized) {
        const rankDiff =
          scoreTitleMatch(a.titleLower, normalized, terms) -
          scoreTitleMatch(b.titleLower, normalized, terms)
        if (rankDiff !== 0) return rankDiff
      }
      return a.item.title.localeCompare(b.item.title)
    })
    .map(({ item, path }) => ({ item, path }))
}
