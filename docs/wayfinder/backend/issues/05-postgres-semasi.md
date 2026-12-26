# Postgres şeması ve sorgu yazımı

Type: grilling
Status: resolved
Blocked by: 03, 04

## Question

Tablolar, tipler ve sorgular nasıl düzenlenir?

- Şemalar: uygulama tabloları ve `river`.
- Son tablo listesi; `jobs` ve durum olayları kararının etkisi.
- Durumlar için `CHECK`, foreign key'ler, JSONB kalan alanlar, index'ler.
- Sorgular: sqlc veya elle pgx. Segment kuralının SQL'i çalışırken kurulur, sqlc onu kapsayamaz.
- goose migration düzeni, River migration'ı ve seed'in sırası.

"Transaction ve kilit sırası" kararından gelenler:

- Son kontrol (izin, adres, segment kuralı) 100 kişi için ne kadar sürer? Sırasına 50 ms'den fazla geç kalan tur göndermez.
- Hazırlama `INSERT … SELECT` olduğu için `deliveries.id` değerini veritabanı üretir. Hangi tip ve hangi üretici?

## Answer

Kararlar: D56 (yeni), D1, D25 ve D32 (değişti). Elenen seçenekler ve ölçümler: [ADR 0001](../../../adr/0001-davranis-verisi-jsonb.md), [ADR 0029](../../../adr/0029-postgres-semasi.md). Tablolar ve index'ler: [spec §3](../../../spec.md). Kod karşılığı: [design/backend.md](../../../design/backend.md), Sorgular ve migration'lar.

- **Davranış tablosu JSONB oldu:** Olay başına tek satır, tek index. Kural olayları bir kez okuyarak sayar; 10×10 sınırı kaldı, zaman aşımı eklenmedi.
- **Son kontrol 100 kişi için en fazla 4,8 ms** sürdü; 50 ms'lik geç kalma payına sığar.
- **`deliveries.id`:** Postgres 18'in `uuidv7()` fonksiyonu.
- **Durumlar** `text` ve `CHECK`; foreign key'ler iki istisnayla vardır.
- **İzinler** `customer_consents` tablosuna taşındı, yalnızca anlık değer tutulur.
- **Sorgular** elle pgx, sqlc yok.
- **Açılış:** kilit, goose, River, seed (tek transaction).
- **Bulunan açıklar:** İzin değiştirici, araya giren STOP'u ezip izni geri açabilirdi. Provider'da bulunamayan kişinin tekrar mı ilk gönderim mi sayılacağı yazılmamıştı.
