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
	exclusion    = regexp.MustCompile(`\b(?:disinda|disindaki|disindakiler|disindakilere|haric|yasamayan|oturmayan)`)
	plainLetters = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u")
)

// PosesAsSystem tells that a text imitates a conversation, a system message or our answer format. A
// campaign request has no reason to.
func PosesAsSystem(text string) bool { return fakeOrder.MatchString(foldTurkish(text)) }

// CitiesIn lists the known cities that a text names.
func CitiesIn(text string) []string {
	words := strings.FieldsFunc(foldTurkish(text), func(r rune) bool { return !unicode.IsLetter(r) })
	var named []string
	for _, city := range Cities {
		if slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(word, foldTurkish(city)) }) {
			named = append(named, city)
		}
	}
	return named
}

// Cities lists the cities that the rule holds its customers to. "In İzmir or a woman" holds nobody to
// İzmir. "Not in İzmir" counts only when the request excludes that very city.
func (r Rule) Cities(request string) []string {
	request = foldTurkish(request)
	var cities []string
	for _, group := range r.All {
		var held []string
		for _, c := range group.Any {
			if c.Field != "city" {
				held = nil
				break
			}
			named := slices.Clone(c.Value.List)
			if c.Value.Text != nil {
				named = append(named, *c.Value.Text)
			}
			if (c.Op == OpNeq) != c.Negate {
				named = slices.DeleteFunc(named, func(city string) bool { return !excludes(request, city) })
			}
			held = append(held, named...)
		}
		cities = append(cities, held...)
	}
	return cities
}

// excludes looks for "İzmir dışında" and the like within one sentence of an already folded request.
func excludes(request, city string) bool {
	for sentence := range strings.FieldsFuncSeq(request, func(r rune) bool { return strings.ContainsRune(".!?\n", r) }) {
		if _, after, isNamed := strings.Cut(sentence, foldTurkish(city)); isNamed && exclusion.MatchString(after) {
			return true
		}
	}
	return false
}

// foldTurkish makes "İZMİR", "Izmir" and "izmir" the same.
func foldTurkish(text string) string {
	return plainLetters.Replace(strings.ToLowerSpecial(unicode.TurkishCase, foldLookalikes(text)))
}
