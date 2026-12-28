# Koşunun gözlemlenmesi

Type: grilling
Status: resolved
Blocked by: 06

## Question

Arıza sırasında ne olduğu Grafana'da nasıl okunur?

- Arızanın başlangıcı ve bitişi grafiklerin üzerinde nasıl işaretlenir? İki mevcut dashboard yeter mi?
- Öldürülen süreç, henüz yollamadığı iz, log ve metriği kaybeder. Ne kaybolur, kabul edilir mi?
- Koşu, kampanya ve batch izleri nasıl bağlanır? `campaign_id` (D61) yeter mi?
- Bugün görünmeyen ama senaryoların sorduğu ne var: lider değişimi, bir servisin yokluğu, kurtarma süresi?
- Yeni metrikler az değerli etiket kuralını bozmaz.

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Arıza işareti:** Koşu yöneticisi her arıza için Grafana'nın işaret API'sine (`/api/annotations`) gerçek başlangıç ve bitiş saatiyle bir aralık yazar; bitişi sonradan ekler. "Gönderim yeniden başladı" nokta olarak yazılır, aradaki boşluk kurtarma süresini gösterir.
   - İşaretler koşu ve arıza kimliğiyle etiketlenir. Yeniden başlayan yönetici önce koşunun işaretlerini arar, eksik olanı ekler. API tekrara karşı korumaz.
   - Grafana kapalıysa işaret atlanır; koşu beklemez, sonucu değişmez.
   - **Elenen:** Loki'den okunan işaret. Dokümanında aralık yoktur, her satır tek nokta olur.
2. **Yeni dashboard yok.** Sistem ve kampanya sayfaları işaretleri etiketle gösterir. Koşu ekranındaki "Grafana'da aç", sistem sayfasını koşunun 1 dakika öncesinden 1 dakika sonrasına kadar açar. Grafana'nın portu `GRAFANA_PORT` ayarından gelir.
3. **Servislerin durumu:** Yönetici, kapıdan aldığı durumu `scc_service_up` metriğiyle verir. Tek etiketi servis adıdır, değeri ayakta olan container sayısıdır (`worker` için 0-3). Sistem sayfasına "Servisler" paneli eklenir. Docker soketi yoksa panel boştur.
   - **Neden:** Valkey ve Postgres kendi metriğini yollamaz; ölen sürecin metriğinin kesilmesi de hemen görünmeyebilir.
4. **Veritabanından okunan sayıları yalnızca `api` ölçmeye devam eder** (bekleyen kişi, en eski iş, kanalın kalan beklemesi, üst üste hata). Bu panellerin açıklamasına "`api` veya Postgres kapalıyken yenilenmez" yazılır. Güncel sayılar koşu ekranındadır; Postgres ölüyken onlar da son halinde kalır. Gönderim grafikleri `worker`'dan gelir, `api` ölünce sürer.
5. **Lider değişimi ve kurtarma süresi metrik olmaz,** ikinci ölçüm iki farklı sayı üretebilirdi. Yönetici koşunun olaylarını `campaign_id` ve `run_id` ile loga da yazar. Kampanya sayfasının "Zaman çizelgesi" paneli yöneticinin loglarını da okur; arıza, lider değişimi ve kurtarma kampanyanın olaylarıyla sırayla görünür.
6. **Bağ `campaign_id`'dir (D61).** Her koşunun tek kampanyası vardır. Uygulama koşuyu bilmez; `run_id` yalnızca yöneticinin loglarında ve işaretlerde bulunur. İkisi de metrik etiketi olmaz.
7. **Öldürülen sürecin yollayamadığı veri kaybolur, bu bilinen sınırdır.** Ayarlara göre yaklaşık son 1 saniyenin izi ve logu ile son 5 saniyenin metriği gider. Yarım kalan batch'in izi hiç görünmez, çünkü iz adım bitince yollanır. Sözler Grafana'dan değil, Postgres'ten ve provider'ın kaydından denetlendiği için sonuç etkilenmez. Sınır sistem sayfasında ve belgede yazar. Son loglar `docker logs` çıktısında kalır.
   - **Elenen:** Her izi anında yollamak; gönderimi yavaşlatır.

**Ölçüm** (28 Aralık 2026, geçici `grafana/otel-lgtm` 0.44.0 container'ı, Grafana 13.4.0): parola vermeden işaret eklendi, `PATCH` ile bitiş saati yazıldı ve etiketle arama ikisini birlikte döndürdü. Aynı istek iki kez gidince iki işaret oluştu.

**Kaynaktan okundu, denenmedi:** kayıp süreleri (`telemetry.go`: iz 1, metrik 5 saniye; log için OTel kütüphanesinin varsayılanı 1 saniye) ve [Loki işaretlerinin sınırı](https://grafana.com/docs/grafana/latest/datasources/loki/annotations/). İşaretin repodan yüklenen dashboard'larda etiketle görünmesi de denenmedi. [İşaret API'si](https://grafana.com/docs/grafana/latest/developers/http_api/annotations/) Grafana 13'te eskiyen API'ler arasındadır; imaj sürümü sabit olduğu için bugün çalışır, sürüm yükseltilirken kontrol edilir.
