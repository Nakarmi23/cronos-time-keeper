package service

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// slugify turns a name into a lowercase, hyphenated ASCII slug, e.g.
// "Café Ölwerk!" becomes "cafe-olwerk". Characters without an ASCII base
// letter are dropped, so the result may be empty.
func slugify(name string) string {
	stripMarks := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	ascii, _, _ := transform.String(stripMarks, name)

	var b strings.Builder
	pendingHyphen := false
	for _, r := range strings.ToLower(ascii) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingHyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			pendingHyphen = false
		} else {
			pendingHyphen = true
		}
	}
	return b.String()
}

// validateSlug checks a user-chosen slug: lowercase letters, digits and
// single hyphens between them, and not all digits (a number on the command
// line always means an ID).
func validateSlug(slug string) error {
	if slug == "" || slugify(slug) != slug {
		return fmt.Errorf("%w: %q must be lowercase letters, digits and hyphens", ErrInvalidSlug, slug)
	}
	if allDigits(slug) {
		return fmt.Errorf("%w: %q is all digits, which would read as an ID", ErrInvalidSlug, slug)
	}
	return nil
}
