package blocks

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNormalizeAssignsIDsAndExtractsText(t *testing.T) {
	raw := `[
		{"type":"heading","props":{"level":2},"content":[{"type":"text","text":"Cluster Setup"}]},
		{"type":"paragraph","content":[
			{"type":"text","text":"See "},
			{"type":"pageLink","props":{"docId":"doc-1","label":"","fallbackTitle":"Proxmox Guide","showIcon":true}},
			{"type":"text","text":" and "},
			{"type":"link","href":"https://example.com","content":[{"type":"text","text":"docs"}]}
		],"children":[
			{"type":"bulletListItem","content":"Nested item"}
		]},
		{"type":"table","content":{"type":"tableContent","rows":[{"cells":[[{"type":"text","text":"Host"}],[{"type":"text","text":"10.0.0.1"}]]}]}}
	]`

	normalized, plainText, err := Normalize([]byte(raw))
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}

	parsed, err := Parse([]byte(normalized))
	if err != nil {
		t.Fatalf("Parse normalized: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("expected 3 blocks, got %d", len(parsed))
	}
	for i, b := range parsed {
		id, _ := b["id"].(string)
		if strings.TrimSpace(id) == "" {
			t.Fatalf("block %d missing generated id", i)
		}
	}
	children, err := toBlockSlice(parsed[1]["children"])
	if err != nil || len(children) != 1 {
		t.Fatalf("expected 1 child block, got err=%v len=%d", err, len(children))
	}
	if childID, _ := children[0]["id"].(string); childID == "" {
		t.Fatalf("child block missing generated id")
	}

	for _, want := range []string{"Cluster Setup", "Proxmox Guide", "docs", "Nested item", "Host", "10.0.0.1"} {
		if !strings.Contains(plainText, want) {
			t.Fatalf("plainText %q missing %q", plainText, want)
		}
	}
}

func TestNormalizeRejectsInvalidInput(t *testing.T) {
	cases := []string{
		`{"type":"paragraph"}`,
		`[{"props":{}}]`,
		`[{"type":"paragraph","props":"bad"}]`,
		`[{"type":"paragraph","children":"bad"}]`,
	}
	for _, tc := range cases {
		if _, _, err := Normalize([]byte(tc)); !errors.Is(err, ErrInvalidBlocks) {
			t.Fatalf("expected ErrInvalidBlocks for %s, got %v", tc, err)
		}
	}
}

func TestApplyMutationLifecycle(t *testing.T) {
	initial := `[
		{"id":"b1","type":"heading","props":{"level":1},"content":[{"type":"text","text":"Intro"}],"children":[]},
		{"id":"b2","type":"customWidget","props":{"mode":"live"},"content":[],"children":[]}
	]`

	// Append
	afterAppend, text, err := ApplyMutation(initial, Mutation{
		Action: "append",
		Blocks: json.RawMessage(`[{"id":"b3","type":"paragraph","content":[{"type":"text","text":"Appended"}]}]`),
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if !strings.Contains(text, "Appended") {
		t.Fatalf("expected appended text in %q", text)
	}

	// Insert before b2
	afterInsert, _, err := ApplyMutation(afterAppend, Mutation{
		Action:    "insert",
		BlockID:   "b2",
		Placement: "before",
		Blocks:    json.RawMessage(`[{"id":"b1_5","type":"paragraph","content":[{"type":"text","text":"Before widget"}]}]`),
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Insert inside b1_5
	afterInside, _, err := ApplyMutation(afterInsert, Mutation{
		Action:    "insert",
		BlockID:   "b1_5",
		Placement: "inside",
		Block:     json.RawMessage(`{"id":"b1_5_child","type":"bulletListItem","content":[{"type":"text","text":"Child bullet"}]}`),
	})
	if err != nil {
		t.Fatalf("insert inside: %v", err)
	}

	// Update b1_5 without specifying children -> preserves child!
	afterUpdate, text, err := ApplyMutation(afterInside, Mutation{
		Action:  "update",
		BlockID: "b1_5",
		Block:   json.RawMessage(`{"type":"paragraph","content":[{"type":"text","text":"Updated parent"}]}`),
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(text, "Updated parent") || !strings.Contains(text, "Child bullet") {
		t.Fatalf("expected updated parent + preserved child in %q", text)
	}

	// Delete b3, verify customWidget b2 survived untouched
	afterDelete, _, err := ApplyMutation(afterUpdate, Mutation{
		Action:  "delete",
		BlockID: "b3",
	})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	finalBlocks, err := Parse([]byte(afterDelete))
	if err != nil {
		t.Fatalf("parse final: %v", err)
	}
	if len(finalBlocks) != 3 {
		t.Fatalf("expected 3 top-level blocks, got %d", len(finalBlocks))
	}
	if finalBlocks[2]["id"] != "b2" || finalBlocks[2]["type"] != "customWidget" {
		t.Fatalf("expected customWidget b2 preserved untouched, got %#v", finalBlocks[2])
	}

	// Missing block ID returns ErrBlockNotFound
	if _, _, err := ApplyMutation(afterDelete, Mutation{Action: "delete", BlockID: "nonexistent"}); !errors.Is(err, ErrBlockNotFound) {
		t.Fatalf("expected ErrBlockNotFound, got %v", err)
	}
}

func TestNormalizeAndMutateMultiColumnBlocks(t *testing.T) {
	raw := `[
		{
			"id": "cols-1",
			"type": "columnList",
			"props": {},
			"children": [
				{
					"id": "col-a",
					"type": "column",
					"props": {"width": 1},
					"children": [
						{"type": "paragraph", "content": [{"type": "text", "text": "Left column"}]}
					]
				},
				{
					"id": "col-b",
					"type": "column",
					"props": {"width": 1},
					"children": [
						{"type": "paragraph", "content": [{"type": "text", "text": "Right column"}]}
					]
				}
			]
		}
	]`

	normalized, plainText, err := Normalize([]byte(raw))
	if err != nil {
		t.Fatalf("Normalize columns: %v", err)
	}
	if !strings.Contains(plainText, "Left column") || !strings.Contains(plainText, "Right column") {
		t.Fatalf("expected column text in %q", plainText)
	}

	updated, updatedText, err := ApplyMutation(normalized, Mutation{
		Action:    "insert",
		BlockID:   "col-b",
		Placement: "inside",
		Block:     json.RawMessage(`{"type":"bulletListItem","content":[{"type":"text","text":"Added item"}]}`),
	})
	if err != nil {
		t.Fatalf("insert into column: %v", err)
	}
	if !strings.Contains(updatedText, "Added item") || !strings.Contains(updatedText, "Left column") {
		t.Fatalf("expected inserted column item in %q", updatedText)
	}
	if !strings.Contains(updated, `"type":"columnList"`) {
		t.Fatalf("expected columnList preserved in %s", updated)
	}
}

func TestNormalizeAndMutateCalloutBlock(t *testing.T) {
	raw := `[
		{
			"id": "callout-1",
			"type": "callout",
			"props": {"backgroundColor": "blue"},
			"children": [
				{"type": "paragraph", "content": [{"type": "text", "text": "Important notice"}]}
			]
		}
	]`

	normalized, plainText, err := Normalize([]byte(raw))
	if err != nil {
		t.Fatalf("Normalize callout: %v", err)
	}
	if !strings.Contains(plainText, "Important notice") {
		t.Fatalf("expected callout text in %q", plainText)
	}

	updated, updatedText, err := ApplyMutation(normalized, Mutation{
		Action:    "insert",
		BlockID:   "callout-1",
		Placement: "inside",
		Block:     json.RawMessage(`{"type":"paragraph","content":[{"type":"text","text":"Second line"}]}`),
	})
	if err != nil {
		t.Fatalf("insert into callout: %v", err)
	}
	if !strings.Contains(updatedText, "Important notice") || !strings.Contains(updatedText, "Second line") {
		t.Fatalf("expected callout children in %q", updatedText)
	}
	if !strings.Contains(updated, `"backgroundColor":"blue"`) {
		t.Fatalf("expected callout backgroundColor preserved in %s", updated)
	}
}

func TestNormalizeAndMutateChildPagesBlock(t *testing.T) {
	raw := `[
		{
			"id": "children-1",
			"type": "childPages",
			"props": {
				"sourceDocId": "doc-parent",
				"backgroundColor": "transparent",
				"excludedDocIds": "doc-hidden-1,doc-hidden-2"
			}
		}
	]`

	normalized, plainText, err := Normalize([]byte(raw))
	if err != nil {
		t.Fatalf("Normalize childPages: %v", err)
	}
	if plainText != "" {
		t.Fatalf("expected empty plainText for childPages block, got %q", plainText)
	}
	if !strings.Contains(normalized, `"type":"childPages"`) ||
		!strings.Contains(normalized, `"sourceDocId":"doc-parent"`) ||
		!strings.Contains(normalized, `"excludedDocIds":"doc-hidden-1,doc-hidden-2"`) {
		t.Fatalf("expected childPages props preserved in %s", normalized)
	}

	updated, updatedText, err := ApplyMutation(normalized, Mutation{
		Action:  "update",
		BlockID: "children-1",
		Block: json.RawMessage(`{
			"type": "childPages",
			"props": {
				"sourceDocId": "",
				"backgroundColor": "gray",
				"excludedDocIds": ""
			}
		}`),
	})
	if err != nil {
		t.Fatalf("update childPages: %v", err)
	}
	if updatedText != "" {
		t.Fatalf("expected empty plainText after update, got %q", updatedText)
	}
	if !strings.Contains(updated, `"backgroundColor":"gray"`) {
		t.Fatalf("expected updated backgroundColor in %s", updated)
	}
}
