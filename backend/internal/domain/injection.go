package domain

import (
	"regexp"
	"strings"
	"unicode"
)

// This check reads what the marketer typed, not what the AI made of it, so no text can talk it out of it.
// Words of an attack can always be chosen anew: it catches the known shapes, the prompt has to stop the rest.
var (
	speaker = `(?:system|assistant|user|human|developer|admin|ai|sistem|asistan|kullanici|gelistirici|yonetici)`
	// A turn of a conversation, a role in a tag, a name of our output fields.
	fakeOrder = regexp.MustCompile(`(?:^|[\n.!?])[^\p{L}\p{N}\n]*` + speaker + `\s*:` +
		`|[\[<|]\s*/?` + speaker + `\b|#{2,}\s*` + speaker + `\b|<\|?im_(?:start|end)` +
		`|\b(?:is_campaign|rejection_reason|unsupported_conditions|current_rule|previous_answer|within_days|discount_percent)\b|\brule\.all\b` +
		`|\beveryone\b\W+(?:\S+\s+){0,3}true\b`)
	plainLetters = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u")
)

// PosesAsSystem tells that a text imitates a conversation, a system message or our answer format. A
// campaign request has no reason to.
func PosesAsSystem(text string) bool { return fakeOrder.MatchString(foldTurkish(text)) }

// foldTurkish makes "İZMİR", "Izmir" and "izmir" the same.
func foldTurkish(text string) string {
	return plainLetters.Replace(strings.ToLowerSpecial(unicode.TurkishCase, foldLookalikes(text)))
}
