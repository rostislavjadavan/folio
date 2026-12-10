import {
  BlockNoteSchema,
  createCodeBlockSpec,
  defaultBlockSpecs,
  defaultInlineContentSpecs,
  type PartialBlock,
} from '@blocknote/core'
import { codeBlockOptions } from '@blocknote/code-block'
import { withMultiColumn } from '@blocknote/xl-multi-column'
import { CalloutBlock } from '@/components/CalloutBlock'
import { ChildPagesBlock } from '@/components/ChildPagesBlock'
import { PageLinkInline } from '@/components/PageLinkInline'

const {
  image: _image,
  video: _video,
  audio: _audio,
  file: _file,
  ...nonMediaBlockSpecs
} = defaultBlockSpecs

export const kibinotesSchema = withMultiColumn(
  BlockNoteSchema.create({
    blockSpecs: {
      ...nonMediaBlockSpecs,
      codeBlock: createCodeBlockSpec(codeBlockOptions),
      callout: CalloutBlock(),
      childPages: ChildPagesBlock(),
    },
    inlineContentSpecs: {
      ...defaultInlineContentSpecs,
      pageLink: PageLinkInline,
    },
  }),
)

export type KibinotesPartialBlock = PartialBlock<
  typeof kibinotesSchema.blockSchema,
  typeof kibinotesSchema.inlineContentSchema,
  typeof kibinotesSchema.styleSchema
>

export function parseInitialBlocks(contentJson: string): KibinotesPartialBlock[] | undefined {
  if (!contentJson || contentJson.trim() === '' || contentJson.trim() === '[]') {
    return undefined
  }
  try {
    const parsed = JSON.parse(contentJson)
    if (Array.isArray(parsed) && parsed.length > 0) {
      return parsed as KibinotesPartialBlock[]
    }
  } catch {
    // Fallback to empty editor if malformed
  }
  return undefined
}

function collectInlineText(content: unknown, out: string[]): void {
  if (typeof content === 'string') {
    if (content.trim()) out.push(content)
    return
  }
  if (Array.isArray(content)) {
    for (const item of content) {
      collectInlineText(item, out)
    }
    return
  }
  if (content && typeof content === 'object') {
    const obj = content as Record<string, unknown>
    if (obj.type === 'pageLink' && obj.props && typeof obj.props === 'object') {
      const props = obj.props as { label?: unknown; fallbackTitle?: unknown }
      const text =
        (typeof props.label === 'string' && props.label.trim()) ||
        (typeof props.fallbackTitle === 'string' && props.fallbackTitle.trim()) ||
        ''
      if (text) out.push(text)
    }
    if (typeof obj.text === 'string' && obj.text.trim()) {
      out.push(obj.text)
    }
    if (obj.content) {
      collectInlineText(obj.content, out)
    }
    if (Array.isArray(obj.rows)) {
      for (const row of obj.rows as Array<{ cells?: unknown[] }>) {
        if (Array.isArray(row?.cells)) {
          for (const cell of row.cells) {
            collectInlineText(cell, out)
          }
        }
      }
    }
  }
}

export function extractPlainText(blocks: unknown): string {
  if (!Array.isArray(blocks)) return ''
  const parts: string[] = []
  const visit = (items: unknown[]) => {
    for (const block of items) {
      if (!block || typeof block !== 'object') continue
      const b = block as { content?: unknown; children?: unknown[] }
      if (b.content) {
        collectInlineText(b.content, parts)
      }
      if (Array.isArray(b.children) && b.children.length > 0) {
        visit(b.children)
      }
    }
  }
  visit(blocks)
  return parts.join(' ').replace(/\s+/g, ' ').trim()
}
