# Mock provider Twilio'yu örnek alır

Mock'un gerçek bir servis gibi davranması istenir. SMS ve email'i aynı biçimde sunduğu ve sonuçları sonradan bildirdiği için Twilio seçildi.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D42, D43.

## Karşılaştırma

Resmi dokümanlardan, 26 Aralık 2026.

| Servis | Tek istekte farklı içerik | Yanıt | Kesin sonuç |
|---|---|---|---|
| [Twilio toplu SMS](https://www.twilio.com/docs/bulk-messaging/api/message-resource) ve [email](https://www.twilio.com/docs/email/api/overview) | Yok, kişiye özel değişken var | 202 ve `operationId` | Sonradan |
| [Infobip](https://www.infobip.com/docs/api/channels/sms/outbound-sms/send-message/send-sms-messages) (SMS) | Var | Mesaj başına durum | Webhook |
| [Resend](https://resend.com/docs/api-reference/emails/send-batch-emails) (email) | Var, en fazla 100 | Mesaj başına kimlik | Webhook |
| [Postmark](https://postmarkapp.com/developer/api/email-api) (email) | Var, en fazla 500 | Mesaj başına durum | Webhook |
| [Amazon SES](https://docs.aws.amazon.com/ses/latest/APIReference-V2/API_SendBulkEmail.html) (email) | Yok, tek şablon | Mesaj başına durum | Bildirim |

Amazon SQS bir kuyruktur, mesajı alıcıya ulaştırmaz; bu yüzden karşılaştırmaya girmedi.

## Elenen seçenekler

- Infobip: farklı içerikleri ve kendi mesaj kimliğimizi kabul eder. Email için ayrı bir örnek gerekirdi. Kullanıcı daha bilinen bir servisi tercih etti; Infobip'in yaygınlığı doğrulanamadı.
- Resend: yalnızca email yollar, SMS ile iki ayrı biçim gerekirdi. `Idempotency-Key` desteği iyidir ama SMS tarafında karşılığı yoktur.
- Bütün hataları istek yanıtında dönen mock (önceki tasarım): daha az iştir, ama kayıp ve sırasız webhook gibi gerçek sorunları göstermez.
- Webhook yerine yalnızca sorgulamak: sonuçlar geç öğrenilir ve provider'a gereksiz istek gider.
- Webhook'u `api` içinde hemen işlemek: yoğun anda yanıt gecikir ve Twilio varsayılan ayarda 5xx yanıtını yeniden denemez.

## Doğrulanamayanlar

- Twilio Email için sonuç webhook'u dokümanda bulunamadı. Email olayları [SendGrid](https://www.twilio.com/docs/sendgrid/for-developers/tracking-events/event) örnek alınarak yapılır.
- Twilio toplu SMS'te geçersiz tek adresin bütün isteği reddettirip reddettirmediği açık yazmıyor. Mock iki durumu da üretir.
