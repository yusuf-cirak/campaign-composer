# 23: Ekran yeni API sözleşmesine geçer

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7, §8; D40, D44, D46, D51, D52, D60

## Ne yapılacak

Prototip onaylandıktan sonra değişen kararlar ekrana ve sahte API'ye işlenir. Backend yazılmaya başlayınca iki taraf aynı sözleşmeyi konuşur.

## Önce bitmesi gerekenler

- [22: Arayüz testleri tarayıcısız çalışır](22-web-testleri-jsdom.md)

## Dikkat

- Yalnızca `web/` değişir, sahte API ile sınanır.
- Şemanın tek kaynağı spec §8'dir.

## Kabul kriterleri

- [x] `schema.ts` spec §8 ile aynıdır: `delivery.status` `sending`, `cancelling`, `cancelled`, `completed`; `cancel_reason` ve `restarted` vardır; `pause` ve listedeki `decide_by` yoktur
  - `scenarios.test.ts` (`… matches the contract`), `contract.test.tsx`; alanlar spec §8 ile karşılaştırıldı
- [x] Durdur, Devam et ve Bitir yerine tek **İptal et** vardır; karar kutusu, geri sayım, "Karar bekliyor" yazısı ve bu kampanyaları listenin başına alma kalkar (D44)
  - `a cancelled channel says why, offers nothing and has no countdown`; `history is shown newest first and says when it is empty`
- [x] **İptal et** kaç kişiye gönderilmeyeceğini ve geri alınamayacağını yazar, odak **Vazgeç** düğmesinde başlar
  - `cancelling asks first, starts on cancel and cannot be taken back`; `the dialog follows the count, and closes when the channel finishes`
- [x] İptal edilen kanal nedenini gösterir: pazarlamacı, metin herkeste reddedildi veya provider isteği reddetti
  - `a cancelled channel says why, offers nothing and has no countdown`
- [x] **Tekrar dene** `{"run": generation.run}` yollar
  - `failed texts offer a single retry`; `request: retry`
- [x] "Yazım yarıda kaldı" yazısı `restarted` alanına bağlıdır; **Tekrar dene** sonrasında yanlışlıkla görünmez
  - `an interrupted text is removed and announced`; `trying again does not say the writing was cut short`
- [x] `generation.run` 0 iken ekran yanıtı kabul eder
  - `a campaign whose first run has not started is shown`
- [x] Kampanya oluştururken gelen `generation_in_progress` hata olarak görünür; aynı key'in 200 yanıtı kampanyayı açar
  - `another generation running is an error, not a campaign`; `trying again after a lost answer sends the same key`
- [x] İstek 2.000, talimat 500 karakterle sınırlıdır ve kutu bunu gösterir
  - `a request longer than 2.000 letters cannot be sent; emoji count once`; `an instruction longer than 500 letters cannot be sent`
- [x] `refused`, `interrupted`, `not_editable`, `not_launchable`, `unrecognized_error` ve `unresolved_variable` için Türkçe metin vardır
  - `every new code has its own Turkish text`
- [x] Hedefi 0 olan kanal takipte tamamlanmış ve boş görünür
  - `a channel nobody is left for is completed and empty`
## Comments

- **Sonuç:** Docker `test` hedefinde 9 dosya, 142 test geçti (27 Aralık 2026).
- **Sözleşme testi (D60):** `web/src/api/contract.test.tsx`, ekranı kullanarak 12 isteği yollar ve gövdeleri `backend/internal/contract/testdata/api/requests/` ile karşılaştırır. İptal ve retry gövdesi bilerek bozulunca ilgili iki test düştü.
- **Örnek yanıtlar:** `responses/` klasörü boş veya yokken test geçer, çıktıda `todo` olarak görünür. Go dosyaları yazınca her biri şemayla denetlenir; şemada olmayan alan da testi düşürür.
- **`cancel_reason` açık metindir:** Bilinmeyen neden kampanyayı gizlemez, ekran genel iptal yazısını gösterir. Diğer neden kodları da böyledir.
- **Uzun metin:** Kutu fazla metni kesmez, kaç karakter kısaltılacağını yazar ve göndermeyi kapatır.
- **Yerleşim:** İptal bandı ve talimat kutusu 1280 x 690, onay penceresi 360 x 740 ekranda gözle kontrol edildi.
