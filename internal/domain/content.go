package domain

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

// A host needs a last label made only of letters, so "15.000" and "1.299TL" are not links.
var hostPattern = regexp.MustCompile(`[\p{L}\d-]+(?:\.[\p{L}\d-]+)*\.\p{L}{2,}(?:[^\p{L}\d]|$)`)

func hasForbiddenLink(value string, allowed []string) bool {
	return slices.ContainsFunc(strings.Fields(value), func(token string) bool {
		if !strings.Contains(token, "://") && !hostPattern.MatchString(token) {
			return false
		}
		token = strings.Trim(token, `.,;:!?()[]"'`)
		if !strings.Contains(token, "://") {
			token = "https://" + token
		}
		link, err := url.Parse(token)
		if err != nil || link.User != nil || (link.Scheme != "https" && link.Scheme != "http") {
			return true
		}
		host := strings.ToLower(link.Hostname())
		return !slices.ContainsFunc(allowed, func(domain string) bool {
			return host == domain || strings.HasSuffix(host, "."+domain)
		})
	})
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
