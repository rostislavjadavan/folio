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
