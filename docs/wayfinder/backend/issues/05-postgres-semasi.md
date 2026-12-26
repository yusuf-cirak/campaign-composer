# Postgres şeması ve sorgu yazımı

Type: grilling
Status: open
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
