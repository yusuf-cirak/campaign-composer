# 21: Kapalı adresler

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §3, §4, §6 (Webhook), §8; D45

## Ne yapılacak

Kalıcı hata veren adrese sonraki kampanyalar mesaj yollamaz ve ekran kaç kişinin hangi nedenle dışarıda kaldığını gösterir. Pazarlamacı isterse bu kişileri o kampanyada yeniden dener.

## Önce bitmesi gerekenler

- [06: Kitleyi ve metinleri düzeltme](06-duzenleme.md)
- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)

## Dikkat

- İzin ile kapalı adres ayrı şeylerdir; STOP ve spam şikâyeti buraya yazılmaz.

## Kabul kriterleri

- [ ] Sabit hat, geçersiz biçim ve var olmayan email adresi hemen kapatır; diğer kanal etkilenmez
- [ ] 30005 ilk kampanyada kapatmaz, ikinci farklı kampanyada kapatır
- [ ] Telefon kapalı, posta kutusu dolu ve içerik reddi adresi kapatmaz
- [ ] Kapatma kaydında neden, provider kodu, kampanya ve tarih bulunur; adresin kendisi bulunmaz
- [ ] Önizleme, hazırlama ve son kontrol kapalı adresi dışarıda bırakır; ekranda nedenlere göre sayı görünür
- [ ] "Kapalı adresleri de dene" açılınca hedef sayı artar; anahtar başlatmadan sonra değişmez ve AI çağrısı yapmaz
- [ ] Anahtar açıkken de izni kapalı kişiye mesaj gitmez
- [ ] Yeniden denenen adrese teslim edilirse adres açılır, hata alırsa kapalı kalır
- [ ] Müşterinin adresi değişince eski kapatma geçersiz olur
- [ ] 10.000 müşteride kitle sayımının süresi, kapalı adres kontrolü olmadan ve varken ölçülür
