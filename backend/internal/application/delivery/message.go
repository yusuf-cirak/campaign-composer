package delivery

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"strings"

	"smart-campaign-composer/internal/domain"
)

// Message is one request to the provider: one text for up to 100 people.
type Message struct {
	Channel  domain.Channel
	Campaign domain.CampaignID
	Batch    domain.BatchID
	Text     string // SMS only
	Subject  string // email only
	HTML     string // email only
	To       []Person
}

// Person is one receiver. The provider puts the variables into the text as they are.
type Person struct {
	Delivery  domain.DeliveryID
	Address   string
	Variables map[string]string
}

var emailLayout = template.Must(template.New("email").Parse(`<!DOCTYPE html>
<html lang="tr"><head><meta charset="utf-8"><title>{{.Subject}}</title></head>

<body style="margin:0;background:#f4f4f5;font-family:Arial,sans-serif;color:#18181b">

<div style="max-width:560px;margin:0 auto;padding:32px;background:#ffffff">

<h1 style="font-size:22px;margin:0 0 16px">{{.Heading}}</h1>

{{range .Paragraphs}}<p style="font-size:16px;line-height:1.5;margin:0 0 16px">{{.}}</p>

{{end}}<p style="margin:24px 0"><a href="{{.ButtonURL}}" style="display:inline-block;padding:12px 20px;background:#18181b;color:#ffffff;text-decoration:none">{{.ButtonText}}</a></p>

<p style="font-size:12px;color:#71717a;margin:24px 0 0">{{.OptOut}}</p>

</div></body></html>`))

// newMessage builds the text without receivers. It reports false when the text holds a variable that
// nobody would fill.
func newMessage(c domain.CampaignState, channel domain.Channel, buttonURL string) (m Message, isReady bool, err error) {
	m = Message{Channel: channel, Campaign: c.ID}
	if channel == domain.SMS {
		if c.SMS == nil {
			return m, false, nil
		}
		m.Text = c.SMS.Text + domain.SMSOptOut
		return m, !domain.HasVariable(m.Text), nil
	}
	if c.Email == nil {
		return m, false, nil
	}
	var page bytes.Buffer
	if err := emailLayout.Execute(&page, struct {
		domain.EmailContent
		ButtonURL, OptOut string
	}{*c.Email, buttonURL, domain.EmailOptOut}); err != nil {
		return m, false, fmt.Errorf("rendering email: %w", err)
	}
	m.Subject, m.HTML = c.Email.Subject, page.String()
	return m, !domain.HasVariable(m.Subject) && !domain.HasUnresolvedVariable(m.HTML), nil
}

// A name must not become a link, nor a variable the provider would fill.
var escapeBraces = strings.NewReplacer("{", "&#123;", "}", "&#125;")

// add appends a receiver with the variables the text uses. An SMS uses none.
func (m *Message) add(r domain.Recipient) {
	person := Person{Delivery: r.Delivery.ID, Address: r.Address, Variables: map[string]string{}}
	for name, value := range domain.Variables(r.FirstName, r.LastName) {
		if strings.Contains(m.HTML, "{{"+name+"}}") {
			person.Variables[name] = escapeBraces.Replace(html.EscapeString(value))
		}
	}
	m.To = append(m.To, person)
}
