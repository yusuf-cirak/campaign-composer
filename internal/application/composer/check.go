package composer

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"smart-campaign-composer/internal/domain"
)

const (
	maxNoteLength  = 300 // reasons, conditions and brief fields are one or two sentences
	maxNotes       = 20
	maxFieldLength = 5000
	maxParagraphs  = 10
)

// decode never returns the library's error: it repeats the input, which may hold a phone or an email.
func decode(raw string, target any) error {
	err := json.Unmarshal([]byte(raw), target, json.RejectUnknownMembers(true))
	if err == nil {
		return nil
	}
	var syntactic *jsontext.SyntacticError
	var semantic *json.SemanticError
	switch {
	case errors.As(err, &syntactic):
		return fmt.Errorf("the answer is not valid JSON at byte %d", syntactic.ByteOffset)
	case errors.As(err, &semantic):
		return fmt.Errorf("the answer does not fit the schema at byte %d", semantic.ByteOffset)
	default:
		return errors.New("the answer does not fit the schema")
	}
}

// ruleResult is a checked rule answer: either a rejection or an audience.
type ruleResult struct {
	rejection string
	channels  []domain.Channel
	audience  domain.Audience
}

// readRule turns the untrusted answer into a result. The problem goes back to the AI once, so it names
// positions and never repeats the answer.
func readRule(raw string) (ruleResult, error) {
	var answer RuleAnswer
	if err := decode(raw, &answer); err != nil {
		return ruleResult{}, err
	}
	if !answer.IsCampaign {
		reason := strings.TrimSpace(answer.RejectionReason)
		if !isNote(reason) {
			return ruleResult{}, fmt.Errorf("rejection_reason must have 1 to %d characters", maxNoteLength)
		}
		return ruleResult{rejection: reason}, nil
	}
	if err := checkBrief(answer.Brief); err != nil {
		return ruleResult{}, err
	}
	if len(answer.Unsupported) > maxNotes ||
		slices.ContainsFunc(answer.Unsupported, func(s string) bool { return !isNote(s) }) {
		return ruleResult{}, fmt.Errorf("unsupported_conditions takes up to %d short texts", maxNotes)
	}
	channels := make([]domain.Channel, 0, len(domain.Channels))
	for _, channel := range answer.Channels {
		if _, err := domain.ParseChannel(string(channel)); err != nil {
			return ruleResult{}, errors.New("channels may hold only sms and email")
		}
		if !slices.Contains(channels, channel) {
			channels = append(channels, channel)
		}
	}
	if len(channels) == 0 {
		channels = append(channels, domain.Channels[:]...)
	}

	unsupported := append([]string{}, answer.Unsupported...)
	rule := domain.Rule{Everyone: answer.Everyone, All: answer.Rule.All}
	if rule.Everyone || len(rule.All) > 0 {
		if err := rule.Validate(); err != nil {
			return ruleResult{}, err
		}
		var unknown []string
		rule, unknown = rule.WithoutUnknownValues()
		unsupported = append(unsupported, unknown...)
	}
	if !rule.Everyone && len(rule.All) == 0 {
		if len(unsupported) == 0 {
			return ruleResult{}, rule.Validate()
		}
		// Nothing of the wanted audience is left. Sending to everybody instead would be wrong.
		return ruleResult{rejection: "İstediğin koşulların hiçbiri desteklenmiyor: " +
			strings.Join(unsupported, ", ") + "."}, nil
	}
	return ruleResult{channels: channels, audience: domain.Audience{
		Rule: rule, Brief: answer.Brief, Unsupported: unsupported,
	}}, nil
}

func isNote(s string) bool { return domain.CheckLength(s, maxNoteLength) == nil }

func checkBrief(b domain.Brief) error {
	for _, text := range []string{b.Offer, b.Tone, b.Goal} {
		if utf8.RuneCountInString(text) > maxNoteLength || strings.ContainsRune(text, 0) {
			return fmt.Errorf("brief texts have at most %d characters", maxNoteLength)
		}
	}
	if b.Offer == "" {
		return errors.New("brief.offer is empty")
	}
	const most = 100
	if b.DiscountPercent != nil && (*b.DiscountPercent < 1 || *b.DiscountPercent > most) {
		return fmt.Errorf("brief.discount_percent must be between 1 and %d or null", most)
	}
	return nil
}

// readTexts checks only the shape. A text that breaks a content rule is stored and shown with its
// problem, because the marketer can repair it for free.
func readTexts(raw string, channels []domain.Channel) (ContentAnswer, error) {
	var answer ContentAnswer
	if err := decode(raw, &answer); err != nil {
		return ContentAnswer{}, err
	}
	var texts []string
	for _, channel := range channels {
		switch {
		case channel == domain.SMS && answer.SMSText != nil:
			texts = append(texts, *answer.SMSText)
		case channel == domain.Email && answer.Email != nil && len(answer.Email.Paragraphs) <= maxParagraphs:
			texts = append(texts, answer.Email.Subject, answer.Email.Heading, answer.Email.ButtonText)
			texts = append(texts, answer.Email.Paragraphs...)
		default:
			return ContentAnswer{}, fmt.Errorf("the text for %s is missing", channel)
		}
	}
	if slices.ContainsFunc(texts, func(s string) bool {
		return utf8.RuneCountInString(s) > maxFieldLength || strings.ContainsRune(s, 0)
	}) {
		return ContentAnswer{}, errors.New("a text is far too long")
	}
	return answer, nil
}
