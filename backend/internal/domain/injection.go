package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// These checks read what the marketer typed, not what the AI made of it, so no text can talk them
// out of it. Words of an attack can always be chosen anew: the pattern saves the call for the known
// shapes, and Campaign.NeedsAcknowledgement holds when it misses one.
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

// MissingCities lists the known cities that the request names and the rule does not. The rule may be
// right, for example when the city is part of the offer, so the marketer decides.
func (r Rule) MissingCities(request string) []string {
	var used []string
	for _, group := range r.All {
		for _, c := range group.Any {
			if c.Field != "city" {
				continue
			}
			used = append(used, c.Value.List...)
			if c.Value.Text != nil {
				used = append(used, *c.Value.Text)
			}
		}
	}
	words := strings.FieldsFunc(foldTurkish(request), func(r rune) bool { return !unicode.IsLetter(r) })
	var missing []string
	for _, city := range Cities {
		isNamed := slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(word, foldTurkish(city)) })
		if isNamed && !slices.Contains(used, city) {
			missing = append(missing, city)
		}
	}
	return missing
}

// foldTurkish makes "İZMİR", "Izmir" and "izmir" the same.
func foldTurkish(text string) string {
	return plainLetters.Replace(strings.ToLowerSpecial(unicode.TurkishCase, foldLookalikes(text)))
}
