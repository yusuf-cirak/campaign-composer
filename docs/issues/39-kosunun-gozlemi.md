# 39: Koşunun Grafana'da görünmesi

Status: done

**Kaynak:** D67, D61; spec §14 (Gözlem), §11; [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Arızalar iki mevcut Grafana sayfasında işaretlenir, servislerin durumu ve koşunun olayları görünür.

## Önce bitmesi gerekenler

- [36](36-provider-arizalari-kosulari.md)
- [37](37-surec-olumleri.md)

## Dikkat

- İşaret API'si tekrarı önlemez; yeniden açılan `runner` önce koşunun işaretlerini arar.
- İşaretlerin repodan yüklenen dashboard'da etiketle görünmesi denenmedi, önce bu denenir.
- Yeni dashboard açılmaz, kimlikler metrik etiketi olmaz.

## Kabul kriterleri

- [x] Her arıza gerçek başlangıç ve bitişiyle iki sayfada görünür, "gönderim yeniden başladı" noktadır
- [x] `runner` ölüp dönünce işaretler çiftlenmez
- [x] Grafana kapalıyken koşu beklemez, sonucu değişmez
- [x] Sistem sayfasındaki "Servisler" paneli ölen servisi gösterir
- [x] Kampanya sayfasının zaman çizelgesi arızayı, lider değişimini ve kurtarmayı kampanyanın olaylarıyla sırayla gösterir
- [x] Veritabanından okunan panellerin açıklaması ve ölen sürecin kaybolan verisi sayfada yazar
- [x] `make test-e2e` panelleri Grafana üzerinden okur

## Sonuç (29 Aralık 2026)

- **Deneme:** Etiketle yazılan işaret, repodan yüklenen iki dashboard'da da görünüyor. Kampanya sayfası `campaign:<kimlik>`, sistem sayfası `scenario` etiketini arar. Grafana'da gözle bakıldı: arıza kırmızı alan, "gönderim yeniden başladı" çizgidir.
- Kampanya sayfasında zamana bağlı çizim olmadığı için "Kabul edilen (kişi / 5 sn)" paneli eklendi; Tempo'daki batch izlerinden okunur.
- Birkaç arıza aynı mesajla bitiyorsa dönüş bir kez çizilir.
- `TestScenario_KilledRunnerKillsOnce`: `runner` ölüp dönünce işaret çiftlenmez, ilk yazmanın yanıtı kaybolsa da. `TestScenario_FaultsOfTheAI`: yanıt vermeyen Grafana koşuyu etkilemez.
- `make test-e2e` içindeki `checkPanels` zaman çizelgesini, "Servisler" ve "Kabul edilen" panellerini ve işaretleri Grafana üzerinden okur.
