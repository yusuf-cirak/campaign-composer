# Webhook ve mock provider sözleşmesi

Type: grilling
Status: resolved
Blocked by: 07

## Question

Provider ile konuşulan sözleşme tam olarak nedir?

- Gönderim isteği ve yanıtı, `batch_id` sorgusu, hata gövdeleri ve kodları, sayfalama.
- Webhook: SMS ve email gövdeleri, imza başlıkları, zaman damgası, olay kimliği, toplu olay.
- `/admin/scenario`: testlerin istediği bütün hata, gecikme ve webhook sorunları nasıl anlatılır?
- Mock provider'ın durumu nerede durur ve yeniden başlayınca ne olur?
- Mock, uygulamanın koduyla hangi tipleri paylaşır? Paylaşılan tip, sözleşme hatasını iki tarafta birden gizler.

## Answer

Kararlar: D59 (yeni), D21, D22 ve D44 (değişti). Elenen seçenekler ve dayanaklar: [ADR 0032](../../../adr/0032-provider-sozlesmesi.md). Alanlar, imza ve senaryo: [spec §9](../../../spec.md); hata ve sorgu kuralları: [spec §6](../../../spec.md).

- **Biçim:** SMS ve email aynı isteği, sorguyu ve webhook dizisini kullanır.
- **Paylaşım:** Mock uygulamanın tiplerini kullanmaz. Sözleşmeyi elle yazılmış örnek dosyalar ve sabit imza örneği tutar.
- **Hata:** `errors[]` birden çok kişiyi gösterebilir. Biri bile kişi göstermiyorsa kanal iptal edilir.
- **Durum:** Bellektedir; tanımadığı eski batch için 503 döner.
- **Senaryo:** Kanal başına yanıtlar, kişi sonuçları ve webhook sorunları.
- **Bulunan açıklar:** Sayfalama okunmazsa batch'in yarısı ikinci kez gönderilirdi. Yanıtsız kalan sorgu kampanyayı sonsuza kadar açık tutardı. İsim alanı email'e HTML, metin de `{%` ile şablon komutu sokabilirdi.
- **Denenmedi:** Yalnızca Twilio ve SendGrid dokümanları okundu.
