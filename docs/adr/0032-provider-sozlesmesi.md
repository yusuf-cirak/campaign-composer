# Provider sözleşmesi: tek biçim, paylaşılmayan tipler

Uygulama ile mock provider arasındaki istek, yanıt, sorgu ve webhook biçimi. Twilio'nun neden örnek alındığı ayrı karardır: [ADR 0017](0017-twilio-ornek-alindi.md).

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D59, D22 ve D42.

## Elenen seçenekler

- **Mock'un istemciyle aynı Go tiplerini kullanması (önceki karar):** Yanlış yazılan bir alan adı iki tarafta birden yanlış olur ve testler geçerdi.
- **SMS ve email için ayrı webhook biçimi:** Gerçeğe daha yakındır (form gövdesi ve JSON dizisi), ama aynı işi yapan iki okuyucu ister. Zor olan geç, çift ve kayıp olaylardır; onlar tek biçimde de sınanır.
- **Etiketleri Twilio gibi istek düzeyinde ve şablonla vermek:** Kişinin eşlemesi şablonun doğru işlenmesine bağlı kalırdı.
- **SendGrid'in ECDSA imzası:** İki taraf da bizimdir, ortak anahtarlı HMAC yeter.
- **Bozuk tek olay için bütün webhook'u reddetmek:** SMS webhook'u yeniden denenmediği için sağlam 99 sonuç kaybolurdu.
- **Mock'un durumunu diske veya Postgres'e yazmak:** Ek iş; Postgres'i paylaşsaydı bizim kesintimiz provider'ı da düşürürdü. Asıl tehlike olan yanlış "bulunamadı" yanıtını 503 kuralı önler.
- **Kampanyayı `runner`'ın bildiği `batch_id`'lerle ayırmak (`campaign_id` etiketi yerine):** `deliveries` yalnızca son `batch_id`'yi tutar; önceki kabul, yani çift mesajın kanıtı görünmezdi.
- **Yanıt alınamayan belirsiz kişiyi `failed` yapmak:** Mesaj gitmiş olabilir. Geç gelen `delivered`, `failed` satırı düzeltemez, `unconfirmed` satırı düzeltir.

## Dayanaklar

Resmi dokümanlardan okundu, 27 Aralık 2026. Hiçbiri gerçek Twilio hesabıyla denenmedi.

- Mesaj listesi varsayılan olarak [50'şer, en fazla 1.000'er](https://www.twilio.com/docs/bulk-messaging/api/message-resource) döner. 100 kişilik batch'te ikinci sayfa okunmazsa 50 kişi yanlışlıkla yeniden gönderilirdi.
- Hata gövdesi `errors[]` dizisidir; her öğede `code`, `message`, `infoUrl` ve `context` bulunur. `Retry-After` 429 ve 503'te yazılıdır (aynı sayfa).
- Değişkenler [Liquid](https://www.twilio.com/docs/bulk-messaging/personalization) ile yerleştirilir, bu yüzden `{%` de komuttur.
- SendGrid olayları JSON dizisi olarak yollar, 24 saate kadar yeniden dener ve [çift olay gelebileceğini](https://www.twilio.com/docs/sendgrid/for-developers/tracking-events/twilio-sendgrid-event-webhook-overview) yazar. İmzaladığı veri [zaman damgası ve ham gövdedir](https://www.twilio.com/docs/sendgrid/for-developers/tracking-events/getting-started-event-webhook-security-features).

## Gerçekten bilerek ayrıldığımız yerler

- Toplu SMS olayları gerçekte [Event Streams](https://www.twilio.com/docs/events) ile gelir ve dört saate kadar yeniden denenir. Mock SMS'i hiç yeniden denemez, çünkü kontrol işi en zor durumda sınanmalıdır.
- Etiketler kişi başınadır ve webhook'ta geri gelir. Twilio'nun toplu SMS olaylarında etiketin geri geldiği dokümanda bulunamadı.
