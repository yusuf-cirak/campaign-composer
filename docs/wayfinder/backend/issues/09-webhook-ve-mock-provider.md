# Webhook ve mock provider sözleşmesi

Type: grilling
Status: open
Blocked by: 07

## Question

Provider ile konuşulan sözleşme tam olarak nedir?

- Gönderim isteği ve yanıtı, `batch_id` sorgusu, hata gövdeleri ve kodları, sayfalama.
- Webhook: SMS ve email gövdeleri, imza başlıkları, zaman damgası, olay kimliği, toplu olay.
- `/admin/scenario`: testlerin istediği bütün hata, gecikme ve webhook sorunları nasıl anlatılır?
- Mock provider'ın durumu nerede durur ve yeniden başlayınca ne olur?
- Mock, uygulamanın koduyla hangi tipleri paylaşır? Paylaşılan tip, sözleşme hatasını iki tarafta birden gizler.
