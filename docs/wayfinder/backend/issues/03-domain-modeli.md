# Domain modeli

Type: grilling
Status: open
Blocked by: 01

## Question

Kampanya, üretim, gönderim ve kitle nesneleri nasıl modellenir? Frontend'in modeli ihtiyacı gösterir, kaynak değildir.

- Nesneler, kimlikler, değer tipleri; her kuralın hangi nesnede durduğu.
- Durum geçişlerini hem domain hem Postgres'in koşullu `UPDATE`'i bilir. Kural iki yerde ayrışmadan nasıl yazılır?
- SMS ve email içeriği, durdurma, bekleme ve neden kodları nasıl tiplenir ki geçersiz durum kurulamasın?
- `jobs` tablosu, kampanya `queued` olduktan sonra değişmediği için kuralın ve metnin gereksiz kopyasıdır. Kalan alanlar kampanyaya taşınsın mı?
- `campaign.launched`, `delivery.expanded`, `delivery.completed` ve `delivery.failed` olayları modular monolith'ten kalmadır. Kampanya durumu aynı transaction'da mı güncellensin?
- Binlerce gönderim tek tek nesne olarak mı yüklenir, toplu SQL ile mi değişir?

Yeni terimler `GLOSSARY.md`'ye yazılır.
