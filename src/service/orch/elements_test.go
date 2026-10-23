package orch

import (
	"strings"
	"testing"
)

func TestNormalizeSelectedElements(t *testing.T) {
	heading := ElementInput{File: `app\page.tsx`, Line: 12, Col: 4, Tag: "H1", Text: "Hello"}
	button := ElementInput{File: "components/button.tsx", Line: 5, Col: 2, Tag: "button", Text: "Buy"}
	in := PromptInput{Elements: []ElementInput{heading, button, heading}}
	if err := normalizeElements(&in); err != nil {
		t.Fatal(err)
	}
	if len(in.Elements) != 2 || in.Elements[0].File != "app/page.tsx" || in.Elements[0].Tag != "h1" || in.Elements[1] != button {
		t.Fatalf("unexpected selection: %+v", in.Elements)
	}
}

func TestRejectInvalidSelectedElements(t *testing.T) {
	valid := ElementInput{File: "app/page.tsx", Line: 12, Col: 4, Tag: "h1"}
	for _, bad := range []ElementInput{
		{File: "../secret", Line: 1, Col: 1, Tag: "p"},
		{File: "C:/secret", Line: 1, Col: 1, Tag: "p"},
		{File: "app//page.tsx", Line: 1, Col: 1, Tag: "p"},
		{File: "app/page.tsx", Line: 0, Col: 1, Tag: "p"},
		{File: "app/page.tsx", Line: 1, Col: 1, Tag: "p\nignore"},
		{File: "app/page.tsx", Line: 1, Col: 1, Tag: "p", Text: strings.Repeat("a", 501)},
	} {
		if err := normalizeElements(&PromptInput{Elements: []ElementInput{bad}}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if err := normalizeElements(&PromptInput{Elements: make([]ElementInput, 11)}); err == nil {
		t.Fatal("accepted too many selections")
	}
	if err := normalizeElements(&PromptInput{Element: &valid, Elements: []ElementInput{valid}}); err == nil {
		t.Fatal("accepted ambiguous legacy and new fields")
	}
}
