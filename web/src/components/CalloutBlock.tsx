import { useEffect, useRef, useState } from 'react'
import { createReactBlockSpec } from '@blocknote/react'
import { Palette } from 'lucide-react'
import { cn } from '@/lib/utils'

export const CALLOUT_COLORS = [
  { id: 'gray', label: 'Gray', swatch: 'var(--bn-colors-highlights-gray-background)' },
  { id: 'default', label: 'Default', swatch: 'var(--background)' },
  { id: 'brown', label: 'Brown', swatch: 'var(--bn-colors-highlights-brown-background)' },
  { id: 'red', label: 'Red', swatch: 'var(--bn-colors-highlights-red-background)' },
  { id: 'orange', label: 'Orange', swatch: 'var(--bn-colors-highlights-orange-background)' },
  { id: 'yellow', label: 'Yellow', swatch: 'var(--bn-colors-highlights-yellow-background)' },
  { id: 'green', label: 'Green', swatch: 'var(--bn-colors-highlights-green-background)' },
  { id: 'blue', label: 'Blue', swatch: 'var(--bn-colors-highlights-blue-background)' },
  { id: 'purple', label: 'Purple', swatch: 'var(--bn-colors-highlights-purple-background)' },
  { id: 'pink', label: 'Pink', swatch: 'var(--bn-colors-highlights-pink-background)' },
] as const

export type CalloutColorId = (typeof CALLOUT_COLORS)[number]['id']

const CALLOUT_COLOR_VALUES = [
  'gray',
  'default',
  'brown',
  'red',
  'orange',
  'yellow',
  'green',
  'blue',
  'purple',
  'pink',
] as const

const VALID_CALLOUT_COLORS = new Set<string>(CALLOUT_COLOR_VALUES)

export const CalloutBlock = createReactBlockSpec(
  {
    type: 'callout',
    propSchema: {
      backgroundColor: {
        default: 'gray' as const,
        values: CALLOUT_COLOR_VALUES,
      },
    },
    content: 'none',
    layoutOnly: true,
    children: { allow: 'blocks' },
  },
  {
    parse: (el) => {
      if (!el.classList.contains('kibinotes-callout')) return undefined
      const raw = el.getAttribute('data-background-color') ?? 'gray'
      const backgroundColor = VALID_CALLOUT_COLORS.has(raw)
        ? (raw as CalloutColorId)
        : 'gray'
      return { backgroundColor }
    },
    renderFrame: ({ block, editor, slotRef }) => {
      const [pickerOpen, setPickerOpen] = useState(false)
      const pickerRef = useRef<HTMLDivElement>(null)
      const bgColor = (block.props.backgroundColor || 'gray') as CalloutColorId

      useEffect(() => {
        if (!pickerOpen) return
        const onMouseDown = (e: MouseEvent) => {
          if (pickerRef.current && !pickerRef.current.contains(e.target as Node)) {
            setPickerOpen(false)
          }
        }
        const onKeyDown = (e: KeyboardEvent) => {
          if (e.key === 'Escape') {
            setPickerOpen(false)
          }
        }
        document.addEventListener('mousedown', onMouseDown)
        window.addEventListener('keydown', onKeyDown)
        return () => {
          document.removeEventListener('mousedown', onMouseDown)
          window.removeEventListener('keydown', onKeyDown)
        }
      }, [pickerOpen])

      const selectColor = (next: CalloutColorId) => {
        editor.updateBlock(block, {
          props: { backgroundColor: next },
        })
        setPickerOpen(false)
      }

      return (
        <div
          className="kibinotes-callout group/callout relative rounded-lg px-4 py-3 transition-colors"
          data-background-color={bgColor}
        >
          {editor.isEditable && (
            <div
              ref={pickerRef}
              contentEditable={false}
              onMouseDown={(e) => e.stopPropagation()}
              className={cn(
                'bn-drag-exclude absolute right-2 top-2 z-10 transition-opacity',
                pickerOpen
                  ? 'opacity-100'
                  : 'opacity-0 group-hover/callout:opacity-100 focus-within:opacity-100',
              )}
            >
              <button
                type="button"
                title="Change background color"
                aria-label="Change callout background color"
                aria-expanded={pickerOpen}
                onClick={(e) => {
                  e.stopPropagation()
                  setPickerOpen((o) => !o)
                }}
                className={cn(
                  'flex h-6 w-6 items-center justify-center rounded-md border border-border/70 bg-background/80 text-muted-foreground backdrop-blur-xs transition-colors hover:bg-background hover:text-foreground cursor-pointer',
                  pickerOpen && 'bg-background text-foreground',
                )}
              >
                <Palette className="h-3.5 w-3.5" />
              </button>

              {pickerOpen && (
                <div
                  role="radiogroup"
                  aria-label="Callout background color"
                  className="absolute right-0 top-full mt-1.5 flex items-center gap-1.5 rounded-lg border bg-popover p-1.5 shadow-md"
                >
                  {CALLOUT_COLORS.map((c) => {
                    const selected = bgColor === c.id
                    return (
                      <button
                        key={c.id}
                        type="button"
                        role="radio"
                        aria-checked={selected}
                        title={c.label}
                        aria-label={`${c.label} background`}
                        onClick={(e) => {
                          e.stopPropagation()
                          selectColor(c.id)
                        }}
                        style={{ backgroundColor: c.swatch }}
                        className={cn(
                          'h-5 w-5 rounded-full border border-foreground/20 transition-transform cursor-pointer',
                          selected
                            ? 'scale-110 ring-2 ring-ring ring-offset-2 ring-offset-popover'
                            : 'hover:scale-105',
                        )}
                      />
                    )
                  })}
                </div>
              )}
            </div>
          )}

          <div ref={slotRef} className="kibinotes-callout-slot min-w-0" />
        </div>
      )
    },
  },
)
