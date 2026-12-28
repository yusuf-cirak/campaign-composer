# 39: Koşunun Grafana'da görünmesi

Status: ready-for-agent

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

- [ ] Her arıza gerçek başlangıç ve bitişiyle iki sayfada görünür, "gönderim yeniden başladı" noktadır
- [ ] `runner` ölüp dönünce işaretler çiftlenmez
- [ ] Grafana kapalıyken koşu beklemez, sonucu değişmez
- [ ] Sistem sayfasındaki "Servisler" paneli ölen servisi gösterir
- [ ] Kampanya sayfasının zaman çizelgesi arızayı, lider değişimini ve kurtarmayı kampanyanın olaylarıyla sırayla gösterir
- [ ] Veritabanından okunan panellerin açıklaması ve ölen sürecin kaybolan verisi sayfada yazar
- [ ] `make test-e2e` panelleri Grafana üzerinden okur
