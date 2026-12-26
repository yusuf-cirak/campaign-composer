# 15: Hazır dashboard ve izler

Status: ready-for-agent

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

- [ ] Dashboard elle işlem yapmadan yüklenir
- [ ] 500 kişilik kampanyanın sayfasında olaylar sırasıyla, 5 batch ayrı satırlarda ve her batch'in sonucu görünür; sayılar `campaign_stats` ile aynıdır
- [ ] İlk AI denemesi başarısız olan kampanyada iki deneme, birincinin hata koduyla birlikte görünür
- [ ] Oluşturma isteğinden AI çağrısına aynı izde gidilir; webhook sonucundan batch izine linkle gidilir
- [ ] Batch izinin kimliği `batch_id`'dir
- [ ] 80 batch'li kampanyada bütün batch'ler listelenir; başka kampanyanın kaydı görünmez
- [ ] Boştaki sistem bir dakika boyunca iz üretmez
- [ ] İki worker çalışırken bekleyen satır metriği DB'deki sayıya eşittir
- [ ] Başarısız iş bir kez loglanır ve kaydı `trace_id` taşır
- [ ] `/metrics` spec §11'deki bütün metrikleri verir
- [ ] Metrik etiketlerinde kampanya veya müşteri ID'si bulunmaz
- [ ] Benzersiz telefon, email, isim ve istek metniyle bütün akış hata yolları dahil çalıştırılır; bu değerler stdout, OTLP, `/metrics` ve River hata kaydında bulunmaz
- [ ] `otel-lgtm` kapalıyken uygulama normal çalışır
