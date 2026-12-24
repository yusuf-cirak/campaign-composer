# 08: Gerçekçi mock provider

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §9; D21, D22

## Ne yapılacak

SMS ve email için batch kabul eden, zaman zaman hata, gecikme ve 429 üreten bağımsız servis. Testler davranışını senaryoyla belirler.

## Önce bitmesi gerekenler

- [02: Proje iskeleti tek komutla açılır](02-proje-iskeleti.md)

## Dikkat

- Uygulama kodunu paylaşmaz; gerçek bir dış servis gibi davranır.

## Kabul kriterleri

- [ ] En fazla 100 mesajlık batch kabul eder ve mesaj başına sonuç döner
- [ ] Kayan 1 saniyelik pencerede kanal başına 100'ü aşan istek 429 alır; iki kanal birbirini etkilemez
- [ ] `Retry-After` hem saniye hem HTTP tarihi olarak döner
- [ ] "Kabul et ama yanıt verme" durumu üretilebilir
- [ ] Tekilleştirme açıkken aynı `message_id` bir kez teslim edilir; kapalıyken iki kez
- [ ] Sorgu açıkken ID ile sonuç döner; kapalıyken desteklenmediğini bildirir
- [ ] Oranlar ayardan gelir; aynı rastgelelik anahtarı aynı sırayı üretir
- [ ] `/admin` dışarıdan erişilemez
