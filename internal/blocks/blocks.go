package blocks

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrInvalidBlocks  = errors.New("invalid blocks JSON")
	ErrBlockNotFound  = errors.New("block not found")
	ErrInvalidAction  = errors.New("invalid block mutation action")
)

// Block represents a BlockNote block object while preserving unknown/custom fields.
type Block map[string]any

// Mutation describes a surgical block-level edit on a document.
type Mutation struct {
	Action        string          `json:"action"` // append | insert | update | delete
	Blocks        json.RawMessage `json:"blocks,omitempty"`
	Block         json.RawMessage `json:"block,omitempty"`
	BlockID       string          `json:"blockId,omitempty"`
	ParentBlockID string          `json:"parentBlockId,omitempty"`
	Placement     string          `json:"placement,omitempty"` // before | after | inside
}

// Parse parses a JSON array of blocks and validates basic block structure.
func Parse(raw []byte) ([]Block, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return []Block{}, nil
	}
	var items []Block
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("%w: must be a JSON array of block objects", ErrInvalidBlocks)
	}
	if items == nil {
		return []Block{}, nil
	}
	return items, nil
}

// Normalize validates a JSON array of blocks, assigns UUIDs to any blocks missing an id,
// ensures props/children have valid shapes, and returns canonical JSON plus extracted plain text.
func Normalize(raw []byte) (string, string, error) {
	items, err := Parse(raw)
	if err != nil {
		return "", "", err
	}
	if err := normalizeSlice(items); err != nil {
		return "", "", err
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrInvalidBlocks, err)
	}
	return string(encoded), ExtractPlainTextFromBlocks(items), nil
}

func normalizeSlice(items []Block) error {
	for i, b := range items {
		if b == nil {
			return fmt.Errorf("%w: block at index %d cannot be null", ErrInvalidBlocks, i)
		}
		if err := normalizeBlock(b); err != nil {
			return err
		}
	}
	return nil
}

func normalizeBlock(b Block) error {
	typeVal, ok := b["type"].(string)
	if !ok || strings.TrimSpace(typeVal) == "" {
		return fmt.Errorf("%w: every block must have a non-empty string 'type'", ErrInvalidBlocks)
	}

	idVal, _ := b["id"].(string)
	if strings.TrimSpace(idVal) == "" {
		b["id"] = uuid.NewString()
	}

	if props, exists := b["props"]; exists && props != nil {
		if _, ok := props.(map[string]any); !ok {
			return fmt.Errorf("%w: block 'props' must be an object", ErrInvalidBlocks)
		}
	} else if !exists {
		b["props"] = map[string]any{}
	}

	if rawChildren, exists := b["children"]; exists && rawChildren != nil {
		children, err := toBlockSlice(rawChildren)
		if err != nil {
			return err
		}
		if err := normalizeSlice(children); err != nil {
			return err
		}
		b["children"] = children
	} else {
		b["children"] = []Block{}
	}

	return nil
}

func toBlockSlice(v any) ([]Block, error) {
	switch typed := v.(type) {
	case []Block:
		return typed, nil
	case []any:
		out := make([]Block, 0, len(typed))
		for i, elem := range typed {
			m, ok := elem.(map[string]any)
			if !ok || m == nil {
				return nil, fmt.Errorf("%w: child block at index %d must be an object", ErrInvalidBlocks, i)
			}
			out = append(out, Block(m))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: block 'children' must be an array", ErrInvalidBlocks)
	}
}

// ExtractPlainText extracts searchable plain text from raw BlockNote JSON.
func ExtractPlainText(contentJSON string) string {
	items, err := Parse([]byte(contentJSON))
	if err != nil {
		return ""
	}
	return ExtractPlainTextFromBlocks(items)
}

// ExtractPlainTextFromBlocks extracts searchable plain text from parsed blocks.
func ExtractPlainTextFromBlocks(items []Block) string {
	var parts []string
	var visit func([]Block)
	visit = func(list []Block) {
		for _, b := range list {
			if b == nil {
				continue
			}
			if content, ok := b["content"]; ok && content != nil {
				collectInlineText(content, &parts)
			}
			if rawChildren, ok := b["children"]; ok && rawChildren != nil {
				if children, err := toBlockSlice(rawChildren); err == nil && len(children) > 0 {
					visit(children)
				}
			}
		}
	}
	visit(items)
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func collectInlineText(content any, out *[]string) {
	switch v := content.(type) {
	case string:
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			*out = append(*out, trimmed)
		}
	case []any:
		for _, item := range v {
			collectInlineText(item, out)
		}
	case map[string]any:
		if t, _ := v["type"].(string); t == "pageLink" {
			if props, ok := v["props"].(map[string]any); ok {
				label, _ := props["label"].(string)
				fallback, _ := props["fallbackTitle"].(string)
				text := strings.TrimSpace(label)
				if text == "" {
					text = strings.TrimSpace(fallback)
				}
				if text != "" {
					*out = append(*out, text)
				}
			}
		}
		if text, ok := v["text"].(string); ok {
			if trimmed := strings.TrimSpace(text); trimmed != "" {
				*out = append(*out, trimmed)
			}
		}
		if nested, ok := v["content"]; ok && nested != nil {
			collectInlineText(nested, out)
		}
		if rows, ok := v["rows"].([]any); ok {
			for _, row := range rows {
				rowMap, ok := row.(map[string]any)
				if !ok {
					continue
				}
				if cells, ok := rowMap["cells"].([]any); ok {
					for _, cell := range cells {
						collectInlineText(cell, out)
					}
				}
			}
		}
	}
}

// ApplyMutation applies a surgical block mutation to existing contentJSON and returns
// the updated canonical contentJSON and extracted plain text.
func ApplyMutation(existingJSON string, m Mutation) (string, string, error) {
	existing, err := Parse([]byte(existingJSON))
	if err != nil {
		return "", "", err
	}

	action := strings.ToLower(strings.TrimSpace(m.Action))
	switch action {
	case "append":
		incoming, err := parseIncomingBlocks(m.Blocks, m.Block)
		if err != nil {
			return "", "", err
		}
		if err := normalizeSlice(incoming); err != nil {
			return "", "", err
		}
		parentID := strings.TrimSpace(m.ParentBlockID)
		if parentID == "" {
			existing = append(existing, incoming...)
		} else {
			updated, found, err := insertIntoTree(existing, parentID, "inside", incoming)
			if err != nil {
				return "", "", err
			}
			if !found {
				return "", "", ErrBlockNotFound
			}
			existing = updated
		}

	case "insert":
		targetID := strings.TrimSpace(m.BlockID)
		if targetID == "" {
			return "", "", fmt.Errorf("%w: blockId is required for insert", ErrInvalidAction)
		}
		placement := strings.ToLower(strings.TrimSpace(m.Placement))
		if placement == "" {
			placement = "after"
		}
		if placement != "before" && placement != "after" && placement != "inside" {
			return "", "", fmt.Errorf("%w: placement must be 'before', 'after', or 'inside'", ErrInvalidAction)
		}
		incoming, err := parseIncomingBlocks(m.Blocks, m.Block)
		if err != nil {
			return "", "", err
		}
		if err := normalizeSlice(incoming); err != nil {
			return "", "", err
		}
		updated, found, err := insertIntoTree(existing, targetID, placement, incoming)
		if err != nil {
			return "", "", err
		}
		if !found {
			return "", "", ErrBlockNotFound
		}
		existing = updated

	case "update":
		targetID := strings.TrimSpace(m.BlockID)
		if targetID == "" {
			return "", "", fmt.Errorf("%w: blockId is required for update", ErrInvalidAction)
		}
		replacement, err := parseSingleBlock(m.Block)
		if err != nil {
			return "", "", err
		}
		// Keep target ID unless explicitly matched.
		replacement["id"] = targetID
		hasExplicitChildren := false
		if _, exists := replacement["children"]; exists {
			hasExplicitChildren = true
		}
		if err := normalizeBlock(replacement); err != nil {
			return "", "", err
		}
		updated, found, err := updateInTree(existing, targetID, replacement, hasExplicitChildren)
		if err != nil {
			return "", "", err
		}
		if !found {
			return "", "", ErrBlockNotFound
		}
		existing = updated

	case "delete":
		targetID := strings.TrimSpace(m.BlockID)
		if targetID == "" {
			return "", "", fmt.Errorf("%w: blockId is required for delete", ErrInvalidAction)
		}
		updated, found, err := deleteFromTree(existing, targetID)
		if err != nil {
			return "", "", err
		}
		if !found {
			return "", "", ErrBlockNotFound
		}
		existing = updated

	default:
		return "", "", fmt.Errorf("%w: action must be 'append', 'insert', 'update', or 'delete'", ErrInvalidAction)
	}

	encoded, err := json.Marshal(existing)
	if err != nil {
		return "", "", fmt.Errorf("encode mutated blocks: %w", err)
	}
	return string(encoded), ExtractPlainTextFromBlocks(existing), nil
}

func parseIncomingBlocks(many, single json.RawMessage) ([]Block, error) {
	if len(strings.TrimSpace(string(many))) > 0 {
		items, err := Parse(many)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, fmt.Errorf("%w: blocks array cannot be empty", ErrInvalidBlocks)
		}
		return items, nil
	}
	if len(strings.TrimSpace(string(single))) > 0 {
		b, err := parseSingleBlock(single)
		if err != nil {
			return nil, err
		}
		return []Block{b}, nil
	}
	return nil, fmt.Errorf("%w: blocks or block is required", ErrInvalidBlocks)
}

func parseSingleBlock(raw json.RawMessage) (Block, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, fmt.Errorf("%w: block object is required", ErrInvalidBlocks)
	}
	var b Block
	if err := json.Unmarshal([]byte(trimmed), &b); err != nil || b == nil {
		return nil, fmt.Errorf("%w: block must be a JSON object", ErrInvalidBlocks)
	}
	return b, nil
}

func insertIntoTree(list []Block, targetID, placement string, incoming []Block) ([]Block, bool, error) {
	for i, b := range list {
		id, _ := b["id"].(string)
		if id == targetID {
			switch placement {
			case "before":
				out := make([]Block, 0, len(list)+len(incoming))
				out = append(out, list[:i]...)
				out = append(out, incoming...)
				out = append(out, list[i:]...)
				return out, true, nil
			case "after":
				out := make([]Block, 0, len(list)+len(incoming))
				out = append(out, list[:i+1]...)
				out = append(out, incoming...)
				out = append(out, list[i+1:]...)
				return out, true, nil
			case "inside":
				var children []Block
				if rawChildren, ok := b["children"]; ok && rawChildren != nil {
					var err error
					children, err = toBlockSlice(rawChildren)
					if err != nil {
						return nil, false, err
					}
				}
				children = append(children, incoming...)
				b["children"] = children
				return list, true, nil
			}
		}

		if rawChildren, ok := b["children"]; ok && rawChildren != nil {
			children, err := toBlockSlice(rawChildren)
			if err != nil {
				return nil, false, err
			}
			updatedChildren, found, err := insertIntoTree(children, targetID, placement, incoming)
			if err != nil {
				return nil, false, err
			}
			if found {
				b["children"] = updatedChildren
				return list, true, nil
			}
		}
	}
	return list, false, nil
}

func updateInTree(list []Block, targetID string, replacement Block, replaceChildren bool) ([]Block, bool, error) {
	for i, b := range list {
		id, _ := b["id"].(string)
		if id == targetID {
			if !replaceChildren {
				if existingChildren, exists := b["children"]; exists {
					replacement["children"] = existingChildren
				}
			}
			list[i] = replacement
			return list, true, nil
		}
		if rawChildren, ok := b["children"]; ok && rawChildren != nil {
			children, err := toBlockSlice(rawChildren)
			if err != nil {
				return nil, false, err
			}
			updatedChildren, found, err := updateInTree(children, targetID, replacement, replaceChildren)
			if err != nil {
				return nil, false, err
			}
			if found {
				b["children"] = updatedChildren
				return list, true, nil
			}
		}
	}
	return list, false, nil
}

func deleteFromTree(list []Block, targetID string) ([]Block, bool, error) {
	for i, b := range list {
		id, _ := b["id"].(string)
		if id == targetID {
			out := make([]Block, 0, len(list)-1)
			out = append(out, list[:i]...)
			out = append(out, list[i+1:]...)
			return out, true, nil
		}
		if rawChildren, ok := b["children"]; ok && rawChildren != nil {
			children, err := toBlockSlice(rawChildren)
			if err != nil {
				return nil, false, err
			}
			updatedChildren, found, err := deleteFromTree(children, targetID)
			if err != nil {
				return nil, false, err
			}
			if found {
				b["children"] = updatedChildren
				return list, true, nil
			}
		}
	}
	return list, false, nil
}
