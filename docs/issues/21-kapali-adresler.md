# 21: Kapalı adresler

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §3, §4, §6 (Webhook), §8; D45

## Ne yapılacak

Kalıcı hata veren adrese sonraki kampanyalar mesaj yollamaz ve ekran kaç kişinin hangi nedenle dışarıda kaldığını gösterir. Pazarlamacı isterse bu kişileri o kampanyada yeniden dener.

## Önce bitmesi gerekenler

- [06: Kitleyi ve metinleri düzeltme](06-duzenleme.md)
- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)

## Dikkat

- İzin ile kapalı adres ayrı şeylerdir; STOP ve spam şikâyeti buraya yazılmaz.

## Kabul kriterleri

- [x] Sabit hat, geçersiz biçim ve var olmayan email adresi hemen kapatır; diğer kanal etkilenmez
  - `TestBlocks_OnlyPermanentFaultsCloseAnAddress`
- [x] 30005 ilk kampanyada kapatmaz, ikinci farklı kampanyada kapatır
  - `TestBlocks_OnlyPermanentFaultsCloseAnAddress`
- [x] Telefon kapalı, posta kutusu dolu ve içerik reddi adresi kapatmaz
  - `TestBlocks_OnlyPermanentFaultsCloseAnAddress`
- [x] Kapatma kaydında neden, provider kodu, kampanya ve tarih bulunur; adresin kendisi bulunmaz
  - `TestBlocks_OnlyPermanentFaultsCloseAnAddress`
- [x] Önizleme, hazırlama ve son kontrol kapalı adresi dışarıda bırakır; ekranda nedenlere göre sayı görünür
  - `TestPrepare_WritesTheAudienceOnceAWorkerIsThere`, `TestSend_LastCheckSkipsWhoeverChanged`, `TestBlocks_OnlyPermanentFaultsCloseAnAddress`. Gerçek tarayıcıda, `docker compose` ortamında gözle bakıldı (2026-12-27): nedenlere göre sayılar göründü
- [x] "Kapalı adresleri de dene" açılınca hedef sayı artar; anahtar başlatmadan sonra değişmez ve AI çağrısı yapmaz
  - `TestEdit_BlockedAddressesCanBeIncluded`, `TestLaunch_ClosesEveryChange`
- [x] Anahtar açıkken de izni kapalı kişiye mesaj gitmez
  - `TestBlocks_TryingAgainOpensWhatWorks`
- [x] Yeniden denenen adrese teslim edilirse adres açılır, hata alırsa kapalı kalır
  - `TestBlocks_TryingAgainOpensWhatWorks`
- [x] Müşterinin adresi değişince eski kapatma geçersiz olur
  - `TestBlocks_TryingAgainOpensWhatWorks`
- [x] 10.000 müşteride kitle sayımının süresi, kapalı adres kontrolü olmadan ve varken ölçülür
  - Herkese giden kampanyada, telefonların %10'u kapalıyken 100 sayım: kontrolle p50 28,7 ms, p95 30,7 ms; kontrolsüz p50 8,7 ms, p95 9,9 ms (2026-12-27)
