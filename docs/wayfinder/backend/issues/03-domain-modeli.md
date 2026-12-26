# Domain modeli

Type: grilling
Status: resolved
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

## Answer

Karar: D54. Elenen seçenekler: [ADR 0027](../../../adr/0027-domain-modeli.md). Kod karşılığı: [design/backend.md](../../../design/backend.md), Domain modeli.

- **Nesneler:** Kampanya, üretim, kampanya kanalı, gönderim. Dördü de ekranlarda görünen şeylerdir.
- **`jobs` ve durum olayları kalktı.** `expanded_at` ve `unique_recipient_count` `campaigns` tablosundadır; kampanya durumu onu değiştiren transaction'da yazılır.
- **Geçiş kuralı** yalnızca `domain`'dedir. SQL okunan eski durumu koşul yapar.
- **Gönderimler:** Sonuç kişiye göre değişiyorsa gruplarla yüklenir, herkeste aynıysa toplu SQL ile değişir.
- **Metin:** Kurala uymayan metin saklanır ama başlatılamaz. Farklı indirim yalnızca uyarıdır; kararı pazarlamacı verir.
- **Bulunan boşluklar:** `failure_stage` kolonu, `unrecognized_error` ve `unresolved_variable` nedenleri eklendi.
