# Kampanyanın hikâyesi kampanya kimliğiyle birleşir

"X kampanyasını oluşturdum, ona ne oldu?" sorusu tek ekrandan cevaplanmalıdır. İzler, loglar ve metrikler bunun için nasıl düzenlenir?

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D61 ve D33.

## Elenen seçenekler

- **Bütün kampanyayı tek iz yapmak:** 8.000 kişilik kampanya 80 batch, 429 beklemeleri ve saatler sonra gelen webhook demektir. İz okunamaz hale gelir ve ne zaman bittiği bilinmez.
- **Ayrı bir `correlation_id` üretmek:** Kampanyanın kimliği ilk istekte bellidir ve ekranın adresinde de yazar. İkinci bir kimlik yalnızca eşleme işi çıkarırdı.
- **Batch'in iz bilgisini Postgres'e yazmak:** `batch_id` ile iz kimliği aynı uzunluktadır (16 bayt), kendisi iz kimliği olur.
- **Her metoda span açmak:** Anlam taşımayan span'ler, kaç AI denemesinin başarısız olduğunu gizler.
- **Örnekleme:** Aranan kampanya kaydedilmemiş olabilirdi.
- **OTel Baggage:** Alanlar provider'a ve AI'a giden isteklerin başlığına yazılırdı.
- **Grafana'nın `/metrics`'i ayrıca toplaması:** Her sayı iki kez görünürdü.
- **Bekleyen satır sayısını her worker'ın vermesi:** İki worker'da toplam iki katı görünürdü.
- **Log düzeyini River'da `info` bırakmak:** İş hatası iki kez loglanırdı.

## Ölçümler

27 Aralık 2026, atılacak kodla, tek çalıştırma. Go 1.27.4, River v0.51.3, otelriver v0.12.0, otelpgx v0.14.0, Postgres 18, `grafana/otel-lgtm` 0.44.0.

| Deneme | Sonuç |
|---|---|
| Saniyede bir boş iş ve bir hatalı iş, 12 saniye, kural yok | 76 span, 3'ü hatalı işe ait |
| Aynısı, iz başlatma kuralı ve iş bulan bir periyodik işle | 6 span, hepsi gerçek işe ait |
| River'ın "Job errored" kaydı | `info` düzeyindedir; logger `warn` iken yazılmadı |
| Batch izinin kimliği `batch_id` | Aynı; provider çağrısı içinde, onu açan işe link var |
| OTLP ve `/metrics` birlikte | İkisi de aynı değeri verdi; ölçüm her çıkış için ayrıca okunur |
| 80 ve 30 batch'lik iki kampanya, `campaign_id` ile arama | 80 batch, 4 hatalı batch, 80 webhook sonucu ve 2 AI denemesi bulundu; öteki kampanya karışmadı |
| Tempo aramasının varsayılan sınırı | 20 iz; 80 batch için sınır elle yükseltilmelidir |
| Loki'de `campaign_id` ile arama | 6 olay sırasıyla geldi |

**Kaynaktan okundu, denenmedi:** Fiber'ın OTel eklentisi istemci IP'sini varsayılan olarak span'e yazar.

**Denenmedi:** Grafana denemesinde veriyi uygulama değil bir betik yolladı. Dashboard'lar sonra 15. ticket'ta çizildi ve gerçek veriyle sınandı.
