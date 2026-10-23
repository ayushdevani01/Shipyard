package orch

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxSelectedElements = 10

var elementTag = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,63}$`)

func normalizeElements(in *PromptInput) error {
	if len(in.Elements) > maxSelectedElements || (in.Element != nil && len(in.Elements) > 0) {
		return fmt.Errorf("%w: use either element or up to ten elements", ErrInvalidInput)
	}
	validate := func(el *ElementInput) error {
		el.File = strings.ReplaceAll(strings.TrimSpace(el.File), `\`, "/")
		if el.File == "" || len(el.File) > 1024 || strings.HasPrefix(el.File, "/") || strings.ContainsAny(el.File, ":\r\n\x00") || el.Line < 1 || el.Col < 1 || !elementTag.MatchString(el.Tag) || utf8.RuneCountInString(el.Text) > 500 {
			return fmt.Errorf("%w: invalid selected element", ErrInvalidInput)
		}
		for _, part := range strings.Split(el.File, "/") {
			if part == "" || part == "." || part == ".." || part == "node_modules" {
				return fmt.Errorf("%w: invalid selected element path", ErrInvalidInput)
			}
		}
		el.Tag = strings.ToLower(el.Tag)
		return nil
	}
	if in.Element != nil {
		el := *in.Element
		if err := validate(&el); err != nil {
			return err
		}
		in.Element = &el
	}
	selected := make([]ElementInput, 0, len(in.Elements))
	seen := map[ElementInput]bool{}
	for _, el := range in.Elements {
		if err := validate(&el); err != nil {
			return err
		}
		if !seen[el] {
			seen[el] = true
			selected = append(selected, el)
		}
	}
	in.Elements = selected
	return nil
}
