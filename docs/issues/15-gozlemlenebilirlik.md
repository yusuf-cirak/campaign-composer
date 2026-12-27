# 15: Hazır dashboard ve izler

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §11; D33, D34, D61

## Ne yapılacak

Uygulama açılınca Grafana'da dolu bir dashboard bulunur. Kampanya sayfasına kampanyanın kimliği yazılınca ona ne olduğu görülür: olaylar, AI denemeleri, batch'ler ve sonuçları.

## Önce bitmesi gerekenler

- [07: Gerçek LLM ile çalışma ve maliyet koruması](07-canli-mod.md)
- [13: Belirsiz sonuç, çökme ve kapanma](13-belirsiz-sonuc-ve-cokme.md)
- [20: Gönderimi iptal etme](20-iptal.md)
- [21: Kapalı adresler](21-kapali-adresler.md)

## Dikkat

- Temel log, metrik ve izler her ticket'ta kendi koduyla yazılır; burada eksikler tamamlanır ve dashboard kurulur.

## Kabul kriterleri

- [x] Dashboard elle işlem yapmadan yüklenir
  - `TestDashboard_TellsWhatHappenedToACampaign` (`make test-e2e`), panelleri Grafana üzerinden kendi sorgularıyla okur
- [x] 500 kişilik kampanyanın sayfasında olaylar sırasıyla, 5 batch ayrı satırlarda ve her batch'in sonucu görünür; sayılar `campaign_stats` ile aynıdır
  - `TestTelemetry_StoryOfACampaign` 5 batch ile span ve olayları; `TestDashboard_TellsWhatHappenedToACampaign` (`make test-e2e`) panellerin gösterdiği sayıları kampanyanın sayılarıyla karşılaştırır
- [x] İlk AI denemesi başarısız olan kampanyada iki deneme, birincinin hata koduyla birlikte görünür
  - `TestTelemetry_StoryOfACampaign`
- [x] Oluşturma isteğinden AI çağrısına aynı izde gidilir; webhook sonucundan batch izine linkle gidilir
  - `TestTelemetry_StoryOfACampaign`
- [x] Batch izinin kimliği `batch_id`'dir
  - `TestTelemetry_StoryOfACampaign`
- [x] 80 batch'li kampanyada bütün batch'ler listelenir; başka kampanyanın kaydı görünmez
  - `TestDashboard_TellsWhatHappenedToACampaign` (`make test-e2e`), yan yana gönderilen iki kampanyayla; 104 batch
- [x] Boştaki sistem bir dakika boyunca iz üretmez
  - `TestTelemetry_IdleSystemMakesNoTraces`; `docker compose` ortamında da 65 saniyede 0 iz ölçüldü
- [x] İki worker çalışırken bekleyen satır metriği DB'deki sayıya eşittir
  - `TestTelemetry_BacklogIsCountedOnce`
- [x] Başarısız iş bir kez loglanır ve kaydı `trace_id` taşır
  - `TestTelemetry_HoldsNoPersonalData`
- [x] `/metrics` spec §11'deki bütün metrikleri verir
  - `TestTelemetry_HoldsNoPersonalData` içindeki `checkMetrics`
- [x] Metrik etiketlerinde kampanya veya müşteri ID'si bulunmaz
  - `checkMetrics`: izin verilen etiket listesi ve bütün sayfada kimlik araması
- [x] Benzersiz telefon, email, isim ve istek metniyle bütün akış hata yolları dahil çalıştırılır; bu değerler stdout, OTLP, `/metrics` ve River hata kaydında bulunmaz
  - `TestTelemetry_HoldsNoPersonalData`
- [x] `otel-lgtm` kapalıyken uygulama normal çalışır
  - `TestTelemetry_WorksWithoutACollector`
