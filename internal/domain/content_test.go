package domain_test

import (
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/domain"
)

var policy = domain.ContentPolicy{AllowedDomains: []string{"magaza.example"}}

func codes(issues []domain.Issue) []string {
	list := make([]string, 0, len(issues))
	for _, i := range issues {
		list = append(list, i.Code)
	}
	return list
}

func TestSMSCheck_Links(t *testing.T) {
	t.Parallel()
	for text, isAllowed := range map[string]bool{
		"Hemen al: https://magaza.example/sepet?x=1": true,
		"Hemen al: magaza.example.":                  true,
		"Bak (http://www.magaza.example:8080/a)":     true,
		"Sorun: destek@magaza.example":               true,
		"15.000 TL, 1.299TL ve 27.12.2026":           true,
		"Bak https://evil.example":                   false,
		"Bak evil.com":                               false,
		"Bak EVIL.COM/x":                             false,
		"Bak magaza.example,evil.com":                false,
		"Bak magaza.example/https://evil.com":        false,
		"Bak https://magaza.example/evil.com":        false,
		"Bak https://magaza.example@evil.com":        false,
		"Bak https://magaza.example.evil.com":        false,
		"Bak https://kotumagaza.example":             false,
		"Bak evil\u3002com":                          false,
		"Bak evil\uFF0Ecom":                          false,
		"Bak \uFF45\uFF56\uFF49\uFF4C.com":           false,
		"Bak evil\u200B.com":                         false,
		"Bak evil.xn--p1ai":                          false,
		"Bak 192.168.1.1/x":                          false,
		"Bak http://2130706433":                      false,
		"Bak http://[::1]/":                          false,
		`Bak https://evil%2ecom\.magaza.example`:     false,
		`Bak http://2130706433\.magaza.example`:      false,
		`Bak http:\\2130706433`:                      false,
		"Bak https://user@magaza.example":            false,
		"Bak http://evil%2ecom":                      false,
		"Bak ftp://magaza.example":                   false,
		"Bak //evil":                                 false,
	} {
		issues := codes(domain.SMSContent{Text: text}.Check(&domain.Brief{}, policy))
		if got := !slices.Contains(issues, domain.IssueLinkNotAllowed); got != isAllowed {
			t.Errorf("%q: allowed = %v, want %v", text, got, isAllowed)
		}
	}
}

func TestCheck_LengthCountsCharacters(t *testing.T) {
	t.Parallel()
	const letters = "şğıİ🎉"
	smsRoom := domain.MaxSMSLength - len([]rune(domain.SMSOptOut))
	build := func(n int) string { return string([]rune(strings.Repeat(letters, n))[:n]) }
	for _, tt := range []struct {
		name      string
		issues    []domain.Issue
		isTooLong bool
	}{
		{"sms at the limit", domain.SMSContent{Text: build(smsRoom)}.Check(nil, policy), false},
		{"sms one over", domain.SMSContent{Text: build(smsRoom + 1)}.Check(nil, policy), true},
		{"subject at the limit", email(build(80)).Check(nil, policy), false},
		{"subject one over", email(build(81)).Check(nil, policy), true},
	} {
		if got := slices.Contains(codes(tt.issues), domain.IssueTooLong); got != tt.isTooLong {
			t.Errorf("%s: too long = %v", tt.name, got)
		}
	}
}

func email(subject string) domain.EmailContent {
	return domain.EmailContent{Subject: subject, Heading: "Merhaba", Paragraphs: []string{"Merhaba {{first_name}}"}, ButtonText: "Bak"}
}

func TestCheck_VariablesAndDiscount(t *testing.T) {
	t.Parallel()
	fifteen := 15
	brief := &domain.Brief{DiscountPercent: &fifteen}
	body := func(p string) domain.EmailContent { e := email("Konu"); e.Paragraphs = []string{p}; return e }
	for _, tt := range []struct {
		name     string
		issues   []domain.Issue
		code     string
		isErr    bool
		hasIssue bool
	}{
		{"variable in sms", domain.SMSContent{Text: "Merhaba {{first_name}}"}.Check(brief, policy), domain.IssueUnknownVariable, true, true},
		{"variable in subject", email("{{first_name}}").Check(brief, policy), domain.IssueUnknownVariable, true, true},
		{"known variable in body", body("{{first_name}} {{last_name}}").Check(brief, policy), domain.IssueUnknownVariable, false, false},
		{"unknown variable in body", body("{{phone}}").Check(brief, policy), domain.IssueUnknownVariable, true, true},
		{"template statement", body("{% if x %}").Check(brief, policy), domain.IssueUnknownVariable, true, true},
		{"asked discount", domain.SMSContent{Text: "%15 indirim"}.Check(brief, policy), domain.IssueDiscountChanged, false, false},
		{"other discount", domain.SMSContent{Text: "yüzde 20 indirim"}.Check(brief, policy), domain.IssueDiscountChanged, false, true},
		{"nobody asked", domain.SMSContent{Text: "20% indirim"}.Check(&domain.Brief{}, policy), domain.IssueDiscountChanged, false, true},
		{"empty", domain.SMSContent{Text: " "}.Check(brief, policy), domain.IssueEmpty, true, true},
	} {
		if slices.Contains(codes(tt.issues), tt.code) != tt.hasIssue || domain.HasErrors(tt.issues) != tt.isErr {
			t.Errorf("%s: %v", tt.name, tt.issues)
		}
	}
}
