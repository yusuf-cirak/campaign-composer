# Davranış verisi olay başına tek satırda, JSONB ile tutulur

Müşteri davranışlarının özellikleri önceden bilinmez ve AI beklenmedik özellikleri sorgulayan kurallar üretir. Olayın bütün özellikleri tek satırdaki JSONB alanındadır; izinli özellikler tek bir Go katalogundadır. Sorgu olayları bir kez okur ve kuralın bütün koşullarını birlikte sayar.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D1, D2. Önceki karar key-value idi, 27 Aralık 2026'da değişti.

## Elenen seçenekler

- **Özellik başına bir satır (key-value, önceki karar):** Tek özellikli filtrede daha hızlıdır. Ancak aynı olayın kategorisi ve fiyatı ayrı satırlarda olduğu için her koşul tabloya yeniden gider. Üç index ister ve diskte üç kattan fazla yer tutar.
- **JSONB, ama koşul başına ayrı alt sorgu:** Küçük kuralda biraz daha hızlıdır, büyük kuralda koşul sayısıyla birlikte yavaşlar.
- **Sayım ve son kontrol için iki farklı SQL:** Zamanla ayrışabilir; ekranda sayılan kişi son kontrolde sebepsiz `skipped` olur.
- **`category` ve `amount` gibi sabit kolonlar:** Yeni veri tiplerini taşıyamaz.
- **"Son 30 günde 3 kez" gibi hazır özet değerler:** Her gün eskir ve farklı bir zaman aralığını yanıtlayamaz.
- **Ayrı bir `event_definitions` tablosu:** Aynı bilgi için ikinci bir yer oluştururdu.

## Ölçüm

27 Aralık 2026, Postgres 18.7, 10.000 müşteri, 300.000 olay, tek bağlantı, veri cache'te, tek çalıştırma. Üç yöntem de aynı sayıda kişiyi seçti. Kod: `research/postgres-schema` branch'i.

| Bütün kitleyi sayma, grup × koşul | Key-value | JSONB, koşul başına alt sorgu | JSONB, tek geçiş (seçilen) |
|---|---|---|---|
| Case'teki İstanbul örneği | 17 ms | 11 ms | 23 ms |
| 3×3 | 757 ms | 296 ms | 72 ms |
| 5×5 | 2,7 sn | 784 ms | 133 ms |
| 10×10 (izin verilen en büyük) | 3 sn'de bitmedi | 2,6 sn | 162 ms |

| Son kontrol, 100 kişi | Key-value, müşteri index'i eklenmiş | JSONB, tek geçiş |
|---|---|---|
| İstanbul örneği | 0,2 ms | 0,4 ms |
| 3×3 | 2,0 ms | 2,9 ms |
| 10×10 | 10,8 ms | 4,8 ms |

Müşteriyle başlayan index olmadan key-value son kontrolü 3×3 kuralda 123 ms sürdü ve 50 ms'lik geç kalma payını aştı. Toplam disk: key-value 179 MB, JSONB 52 MB.

**Üretim kodu** (27 Aralık 2026, seed'in 56.288 olayı, ısınmış cache): 10×10 kuralın iki kanal, kapalı adres nedenleri ve farklı kişi sayısıyla birlikte sayımı 130 ms, ilk çalıştırma 219 ms. Araştırmadaki 162 ms ile uyumludur; olay sayısı farklı olduğundan birebir karşılaştırılamaz. Test: `TestAudience_BiggestRuleIsFastEnough`.

**Eski ölçüm** (Postgres 17, 3 milyon olay, yalnızca filtre): tek özellikte key-value 1,4 ms, alana özel index'li JSONB 5 ms; aynı olayda iki özellikte 18 ms'ye karşı 4 ms. Önceki karar ilk satıra dayanıyordu; çok koşullu kurallar o zaman denenmemişti.

## Bedeli

- Değerin tipini veritabanı değil, yazarken Go kataloğu garanti eder.
- Bütün kitle sayılırken zaman aralığındaki olaylar okunur, süre olay sayısıyla artar. 300.000 olaydan fazlası ve soğuk cache ölçülmedi. Yavaşlarsa özellik başına değil, tek bir `(behavior_type, occurred_at)` index'i denenir.
