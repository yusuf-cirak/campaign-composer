# 19: Teslim sonuçları webhook ve kontrol işiyle gelir

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Webhook, Kontrol işi, İptal ve bitiş); D17, D19, D42, D43, D44, D54, D55

## Ne yapılacak

Provider her mesajın sonucunu sonradan bildirir, sayılar buna göre ilerler ve kampanya tamamlanır. Webhook kaybolursa kontrol işi sonucu kendisi sorar.

## Önce bitmesi gerekenler

- [10: Mesajları limite uyarak gönderme](10-gonderim.md)

## Dikkat

- Webhook güvenilmeyen girdidir: imza, boyut ve biçim kontrol edilmeden kaydedilmez.
- Bu ticket `delivered`, `failed` ve `unconfirmed` sonuçlarını kapsar; tekrar denemeler 12'dedir.

## Kabul kriterleri

- [ ] Bilinmeyen alan taşıyan webhook işlenir, tekrar eden alan taşıyan reddedilir
- [ ] Bozuk webhook gövdesindeki telefon ve email loglarda ve span'lerde bulunmaz
- [ ] Dizideki bozuk tek olay atlanır ve sayılır, diğerleri işlenir
- [ ] İmzası yanlış veya 5 dakikadan eski webhook 403 alır ve hiçbir şey yazmaz
- [ ] Aynı olay 20 kez eşzamanlı gelince tek kez işlenir, sayaç bir kez değişir
- [ ] Sonuç, kabul kaydımızdan önce gelirse kaybolmaz ve sonradan ezilmez
- [ ] Kesin sonuç, geç gelen eski olayla geri alınmaz
- [ ] Eski denemeye ait hata yeni denemeyi etkilemez, eski denemeye ait `delivered` geçerli sayılır
- [ ] Olay yazılıp worker işlerken öldürülünce sonuç kaybolmaz ve sayaç iki kez artmaz
- [ ] Hiç webhook gelmeyince kontrol işi sonuçları bulur
- [ ] Süresi dolan gönderim `unconfirmed` olur ve yeniden gönderilmez; sonuç sonradan gelirse güncellenir
- [ ] Webhook, gönderim ve kontrol işleri aynı kampanyayı birlikte yazarken deadlock oluşmaz ve sayaçların toplamı satır sayısına eşit kalır
- [ ] SMS kanalı bütün sonuçlar gelince, email kanalı bekleyen gönderim kalmayınca `completed` olur
- [ ] Tanınmayan hata kodu gönderimi `unrecognized_error` nedeniyle `failed` yapar; kod logda ve metrikte görünür
- [ ] Aynı sonuç webhook'tan ve kontrol işinden gelince tek kez uygulanır
- [ ] Tamamlandıktan sonra gelen email sonucu sayıları günceller
- [ ] Saniyede 200 olayda webhook yanıt süresi ölçülür ve ticket'a yazılır
- [ ] `webhook_events` telefon, email veya mesaj metni içermez; işlenmiş olaylar 7 gün sonra silinir
- [ ] Son iki sonuç aynı anda işlenince kanal ve kampanya kapanır; aynı kanalda ve iki ayrı kanalda en az 100 tekrar denenir
- [ ] Tur, webhook ve kontrol işi aynı kampanyada aynı anda çalışırken kilitlenme (deadlock) olmaz ve açık kanalda yapılacak iş kalır (spec §12)
- [ ] İzin değiştiricinin geçici kapattığı izne STOP veya spam şikâyeti gelirse izin 2 dakika sonra geri açılmaz
