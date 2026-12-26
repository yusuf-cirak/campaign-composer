# 08: Gerçekçi mock provider

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Webhook), §9; D21, D22, D42, D59

## Ne yapılacak

Twilio'yu örnek alan bağımsız SMS ve email servisi. İsteği kabul eder, sonucu imzalı webhook ile sonradan bildirir. Zaman zaman hata, gecikme ve 429 üretir. Testler davranışını senaryoyla belirler.

## Önce bitmesi gerekenler

- [02: Proje iskeleti tek komutla açılır](02-proje-iskeleti.md)

## Dikkat

- Uygulama kodunu paylaşmaz; gerçek bir dış servis gibi davranır.

## Kabul kriterleri

- [ ] Tek içerik ve kişi başına değişken alır, 202 ve `operationId` döner; yanıtta kişi sonucu bulunmaz
- [ ] Her kişinin sonucunu etiketleriyle birlikte imzalı webhook olarak yollar
- [ ] Kayan 1 saniyelik pencerede kanal başına 100 alıcıyı aşan istek 429 alır; iki kanal birbirini etkilemez
- [ ] `Retry-After` hem saniye hem HTTP tarihi olarak döner
- [ ] `batch_id` sorgusu kabul edilen kişileri ve durumlarını döner; sorgunun hata vermesi senaryoyla üretilebilir
- [ ] Sorgu varsayılan 50'şer kişi döner ve sayfalama çalışır
- [ ] Senaryo sorgunun sayfa boyutunu düşürebilir ve seçilen sayfaya hata verdirebilir
- [ ] Yeniden başlayan mock, tanımadığı eski batch için boş liste değil 503 döner
- [ ] İstek, hata, sorgu ve webhook ortak örnek dosyalarına, imza sabit örneğe uyar; uygulama paketleri import edilmez
- [ ] Yeniden denenen webhook yeni zaman damgasıyla imzalanır
- [ ] Senaryo varken rastgele hata çıkmaz; `DELETE /admin/scenario` normal davranışa döner
- [ ] "Kabul et ama yanıt verme" durumu üretilebilir
- [ ] 400 yanıtı hatalı kişiyi göstererek veya göstermeden üretilebilir
- [ ] Webhook geç, çift, sırasız veya hiç gelmeyecek şekilde ayarlanabilir
- [ ] Webhook 5xx alınca SMS olayı yeniden yollanmaz, email olayı yollanır
- [ ] Spec §9'daki bütün kişi sonuçları üretilebilir; kalıcı adres hataları aynı adreste hep aynıdır
- [ ] Oranlar ayardan gelir; aynı rastgelelik anahtarı aynı sırayı üretir
- [ ] `/admin` dışarıdan erişilemez
