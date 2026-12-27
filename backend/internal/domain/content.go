package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	SMSOptOut   = " RET yaz 1234"
	EmailOptOut = "Bu emailleri almak istemiyorsan aboneliğini buradan kapatabilirsin."

	MaxSMSLength     = 160 // includes the opt-out text
	MaxSubjectLength = 80

	fallbackFirstName = "Değerli Müşterimiz"
)

// Brief is what the first AI call extracted from the prompt. The content call sees only this.
type Brief struct {
	Offer           string `json:"offer"`
	DiscountPercent *int   `json:"discount_percent"`
	Tone            string `json:"tone"`
	Goal            string `json:"goal"`
}

// SMSContent is the SMS template without the opt-out text.
type SMSContent struct {
	Text string `json:"text"`
}

// EmailContent is the email template. Our own HTML layout renders these fields.
type EmailContent struct {
	Subject    string   `json:"subject"`
	Heading    string   `json:"heading"`
	Paragraphs []string `json:"paragraphs"`
	ButtonText string   `json:"button_text"`
}

// Limits against absurd input. The content rules are stricter where it matters, but breaking those only
// marks a text, while breaking these refuses it.
const (
	maxFieldLength = 5000
	maxParagraphs  = 10
)

func checkSize(texts ...string) error {
	for _, text := range texts {
		if utf8.RuneCountInString(text) > maxFieldLength || strings.ContainsRune(text, 0) || !utf8.ValidString(text) {
			return ErrInvalidRequest
		}
	}
	return nil
}

func (s SMSContent) CheckSize() error { return checkSize(s.Text) }

func (e EmailContent) CheckSize() error {
	if len(e.Paragraphs) > maxParagraphs {
		return ErrInvalidRequest
	}
	return checkSize(append([]string{e.Subject, e.Heading, e.ButtonText}, e.Paragraphs...)...)
}

type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

const (
	IssueTooLong         = "too_long"
	IssueEmpty           = "empty"
	IssueUnknownVariable = "unknown_variable"
	IssueLinkNotAllowed  = "link_not_allowed"
	IssueDiscountChanged = "discount_changed"
)

// Issue is one problem of a text. Issues are computed on every read and never stored.
type Issue struct {
	Field    string   `json:"field"`
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
}

// ContentPolicy holds the settings the content checks depend on.
type ContentPolicy struct {
	AllowedDomains []string
}

// Check returns every problem of the SMS text.
func (s SMSContent) Check(brief *Brief, policy ContentPolicy) []Issue {
	c := checker{brief: brief, policy: policy}
	c.text("text", s.Text, false)
	c.length("text", s.Text+SMSOptOut, MaxSMSLength)
	return c.issues
}

// Check returns every problem of the email fields.
func (e EmailContent) Check(brief *Brief, policy ContentPolicy) []Issue {
	c := checker{brief: brief, policy: policy}
	c.text("subject", e.Subject, false)
	c.length("subject", e.Subject, MaxSubjectLength)
	c.text("heading", e.Heading, true)
	if len(e.Paragraphs) == 0 {
		c.add("paragraphs", IssueEmpty, SeverityError)
	}
	for i, paragraph := range e.Paragraphs {
		c.text(fmt.Sprintf("paragraphs.%d", i), paragraph, true)
	}
	c.text("button_text", e.ButtonText, true)
	return c.issues
}

// HasErrors tells whether any issue blocks the launch.
func HasErrors(issues []Issue) bool {
	return slices.ContainsFunc(issues, func(i Issue) bool { return i.Severity == SeverityError })
}

type checker struct {
	brief  *Brief
	policy ContentPolicy
	issues []Issue
}

func (c *checker) add(field, code string, severity Severity) {
	c.issues = append(c.issues, Issue{Field: field, Code: code, Severity: severity})
}

func (c *checker) length(field, value string, limit int) {
	if utf8.RuneCountInString(value) > limit {
		c.add(field, IssueTooLong, SeverityError)
	}
}

func (c *checker) text(field, value string, allowsVariables bool) {
	if strings.TrimSpace(value) == "" {
		c.add(field, IssueEmpty, SeverityError)
		return
	}
	if hasUnknownVariable(value, allowsVariables) {
		c.add(field, IssueUnknownVariable, SeverityError)
	}
	if hasForbiddenLink(value, c.policy.AllowedDomains) {
		c.add(field, IssueLinkNotAllowed, SeverityError)
	}
	if hasOtherDiscount(value, c.brief) {
		c.add(field, IssueDiscountChanged, SeverityWarning)
	}
}

var knownVariables = strings.NewReplacer("{{first_name}}", "", "{{last_name}}", "")

func hasUnknownVariable(value string, allowsVariables bool) bool {
	if allowsVariables {
		value = knownVariables.Replace(value)
	}
	return strings.Contains(value, "{{") || strings.Contains(value, "}}") || strings.Contains(value, "{%")
}

// Phones and mail programs turn more than well-formed URLs into links, so every address anywhere in the
// text counts, not one per word. A host needs a last label that starts with a letter: "15.000" and
// "1.299TL" are not links.
var (
	hostPattern = regexp.MustCompile(`[\p{L}\p{M}\d_-]+(?:\.[\p{L}\p{M}\d_-]+)*\.\p{L}[\p{L}\p{M}\d-]+`)
	ipPattern   = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	portPattern = regexp.MustCompile(`:\d*$`)
	hostOnly    = regexp.MustCompile(`^[\p{L}\p{M}\d-]+(?:\.[\p{L}\p{M}\d-]+)*$`)
)

func hasForbiddenLink(value string, allowed []string) bool {
	value = foldLookalikes(value)
	isForbidden := func(host string) bool {
		host = strings.ToLower(host)
		return !hostOnly.MatchString(host) || !slices.ContainsFunc(allowed, func(domain string) bool {
			return host == domain || strings.HasSuffix(host, "."+domain)
		})
	}
	if ipPattern.MatchString(value) || slices.ContainsFunc(hostPattern.FindAllString(value, -1), isForbidden) {
		return true
	}
	// Addresses such as http://2130706433 or http://evil%2ecom have no visible host name.
	parts := strings.Split(value, "//")
	for i, rest := range parts[1:] {
		before := strings.ToLower(parts[i])
		if !strings.HasSuffix(before, "https:") && !strings.HasSuffix(before, "http:") {
			return true
		}
		if end := strings.IndexFunc(rest, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("/?#", r) }); end >= 0 {
			rest = rest[:end]
		}
		if isForbidden(portPattern.ReplaceAllString(strings.TrimRight(rest, `.,;:!?()[]"'`), "")) {
			return true
		}
	}
	return false
}

// foldLookalikes undoes what browsers undo before they open an address: full-width letters, other
// dots and invisible characters.
func foldLookalikes(value string) string {
	const fullWidthFirst, fullWidthLast, distance = '\uFF01', '\uFF5E', 0xFEE0
	return strings.Map(func(r rune) rune {
		if r >= fullWidthFirst && r <= fullWidthLast {
			r -= distance
		}
		switch {
		case r == '\\': // browsers read it as a slash
			return '/'
		case r == '\u3002' || r == '\uFF61' || r == '\u2024':
			return '.'
		case unicode.Is(unicode.Cf, r) || r == '\u00AD':
			return -1
		default:
			return r
		}
	}, value)
}

var discountPattern = regexp.MustCompile(`(?i)(?:%\s?|yüzde\s+)(\d{1,3})|(\d{1,3})\s?%`)

func hasOtherDiscount(value string, brief *Brief) bool {
	for _, match := range discountPattern.FindAllStringSubmatch(value, -1) {
		percent, err := strconv.Atoi(match[1] + match[2])
		if err != nil || brief == nil || brief.DiscountPercent == nil || *brief.DiscountPercent != percent {
			return true
		}
	}
	return false
}

// Variables returns the values for one person. The fallback keeps the greeting readable.
func Variables(firstName, lastName string) map[string]string {
	if strings.TrimSpace(firstName) == "" {
		firstName = fallbackFirstName
	}
	return map[string]string{"first_name": firstName, "last_name": lastName}
}

// HasUnresolvedVariable reports template variables we have no value for. Launch already rejects such
// texts; this is the last guard before a message leaves.
func HasUnresolvedVariable(parts ...string) bool {
	return slices.ContainsFunc(parts, func(p string) bool { return hasUnknownVariable(p, true) })
}

// HasVariable reports anything that looks like a variable, for texts that may hold none.
func HasVariable(text string) bool { return hasUnknownVariable(text, false) }
