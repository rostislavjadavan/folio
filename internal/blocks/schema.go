package blocks

// SchemaDocument returns the canonical JSON Schema and usage guide for kibinotes'
// BlockNote Block[] JSON format, exposed via REST (/api/schema/blocks) and MCP.
func SchemaDocument() map[string]any {
	return map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"$id":         "kibinotes://schema/blocks",
		"title":       "kibinotes Document Blocks",
		"description": "Canonical BlockNote Block[] JSON array stored in kibinotes documents. Block ids are optional on write (auto-generated as UUIDs when omitted), and plain text for search is extracted automatically on the server.",
		"type":        "array",
		"items": map[string]any{
			"$ref": "#/$defs/Block",
		},
		"$defs": map[string]any{
			"Styles": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"bold":            map[string]any{"type": "boolean"},
					"italic":          map[string]any{"type": "boolean"},
					"underline":       map[string]any{"type": "boolean"},
					"strike":          map[string]any{"type": "boolean"},
					"code":            map[string]any{"type": "boolean"},
					"textColor":       map[string]any{"type": "string"},
					"backgroundColor": map[string]any{"type": "string"},
				},
				"additionalProperties": true,
			},
			"StyledText": map[string]any{
				"type":     "object",
				"required": []string{"type", "text"},
				"properties": map[string]any{
					"type":   map[string]any{"const": "text"},
					"text":   map[string]any{"type": "string"},
					"styles": map[string]any{"$ref": "#/$defs/Styles"},
				},
			},
			"Link": map[string]any{
				"type":     "object",
				"required": []string{"type", "href", "content"},
				"properties": map[string]any{
					"type": map[string]any{"const": "link"},
					"href": map[string]any{"type": "string"},
					"content": map[string]any{
						"type":  "array",
						"items": map[string]any{"$ref": "#/$defs/StyledText"},
					},
				},
			},
			"PageLink": map[string]any{
				"type":        "object",
				"description": "kibinotes custom inline link pill pointing to another document in the same workspace.",
				"required":    []string{"type", "props"},
				"properties": map[string]any{
					"type": map[string]any{"const": "pageLink"},
					"props": map[string]any{
						"type":     "object",
						"required": []string{"docId"},
						"properties": map[string]any{
							"docId":         map[string]any{"type": "string", "description": "Target document UUID"},
							"label":         map[string]any{"type": "string", "description": "Optional custom display label; empty string uses live target page title"},
							"showIcon":      map[string]any{"type": "boolean", "default": true},
							"fallbackTitle": map[string]any{"type": "string", "description": "Fallback title if target document is trashed/deleted"},
						},
					},
				},
			},
			"InlineContent": map[string]any{
				"oneOf": []any{
					map[string]any{"$ref": "#/$defs/StyledText"},
					map[string]any{"$ref": "#/$defs/Link"},
					map[string]any{"$ref": "#/$defs/PageLink"},
				},
			},
			"InlineContentList": map[string]any{
				"oneOf": []any{
					map[string]any{"type": "string"},
					map[string]any{
						"type":  "array",
						"items": map[string]any{"$ref": "#/$defs/InlineContent"},
					},
				},
			},
			"TableContent": map[string]any{
				"type":     "object",
				"required": []string{"type", "rows"},
				"properties": map[string]any{
					"type":         map[string]any{"const": "tableContent"},
					"columnWidths": map[string]any{"type": "array", "items": map[string]any{"type": []string{"number", "null"}}},
					"headerRows":   map[string]any{"type": "integer", "minimum": 0},
					"rows": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"cells"},
							"properties": map[string]any{
								"cells": map[string]any{
									"type": "array",
									"items": map[string]any{
										"oneOf": []any{
											map[string]any{"$ref": "#/$defs/InlineContentList"},
											map[string]any{
												"type": "object",
												"properties": map[string]any{
													"type":    map[string]any{"const": "tableCell"},
													"content": map[string]any{"$ref": "#/$defs/InlineContentList"},
													"props":   map[string]any{"type": "object"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			"Block": map[string]any{
				"type":     "object",
				"required": []string{"type"},
				"properties": map[string]any{
					"id": map[string]any{
						"type":        "string",
						"description": "Stable block UUID. Optional on write; auto-generated if omitted. Use this id for surgical block edits (insert/update/delete).",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "BlockNote block type. Built-in kibinotes types: paragraph, heading, bulletListItem, numberedListItem, checkListItem, toggleListItem, codeBlock, quote, divider, table, callout, childPages, columnList, column. Custom block types are also preserved.",
						"examples": []string{
							"paragraph",
							"heading",
							"bulletListItem",
							"numberedListItem",
							"checkListItem",
							"toggleListItem",
							"codeBlock",
							"quote",
							"divider",
							"table",
							"callout",
							"childPages",
							"columnList",
							"column",
						},
					},
					"props": map[string]any{
						"type":        "object",
						"description": "Type-specific properties (e.g. heading: {level: 1|2|3}, checkListItem: {checked: true|false}, codeBlock: {language: 'bash'}, numberedListItem: {start: 1}, callout: {backgroundColor: 'gray'|'default'|'brown'|'red'|'orange'|'yellow'|'green'|'blue'|'purple'|'pink'}, childPages: {sourceDocId: ''|'<uuid>', backgroundColor: 'transparent'|'default'|'gray'|'brown'|'red'|'orange'|'yellow'|'green'|'blue'|'purple'|'pink', excludedDocIds: ''|'id1,id2'}, column: {width: 1}, common: {textColor, backgroundColor, textAlignment}).",
						"additionalProperties": true,
					},
					"content": map[string]any{
						"description": "Inline content (string or InlineContent[] for text blocks, TableContent for table blocks, omitted for divider).",
						"oneOf": []any{
							map[string]any{"$ref": "#/$defs/InlineContentList"},
							map[string]any{"$ref": "#/$defs/TableContent"},
						},
					},
					"children": map[string]any{
						"type":  "array",
						"items": map[string]any{"$ref": "#/$defs/Block"},
					},
				},
				"additionalProperties": true,
			},
		},
		"examples": []any{
			[]any{
				map[string]any{
					"type":    "heading",
					"props":   map[string]any{"level": 2},
					"content": []any{map[string]any{"type": "text", "text": "Overview", "styles": map[string]any{}}},
				},
				map[string]any{
					"type": "paragraph",
					"content": []any{
						map[string]any{"type": "text", "text": "See ", "styles": map[string]any{}},
						map[string]any{
							"type": "pageLink",
							"props": map[string]any{
								"docId":         "00000000-0000-0000-0000-000000000000",
								"label":         "",
								"showIcon":      true,
								"fallbackTitle": "Related Page",
							},
						},
						map[string]any{"type": "text", "text": " for details.", "styles": map[string]any{}},
					},
				},
				map[string]any{
					"type":    "codeBlock",
					"props":   map[string]any{"language": "bash"},
					"content": []any{map[string]any{"type": "text", "text": "echo hello", "styles": map[string]any{}}},
				},
				map[string]any{
					"type":    "checkListItem",
					"props":   map[string]any{"checked": false},
					"content": []any{map[string]any{"type": "text", "text": "Review deployment checklist", "styles": map[string]any{}}},
				},
			},
		},
	}
}
