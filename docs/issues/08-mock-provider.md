# 08: Gerçekçi mock provider

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Webhook), §9; D21, D22, D42, D59

## Ne yapılacak

Twilio'yu örnek alan bağımsız SMS ve email servisi. İsteği kabul eder, sonucu imzalı webhook ile sonradan bildirir. Zaman zaman hata, gecikme ve 429 üretir. Testler davranışını senaryoyla belirler.

## Önce bitmesi gerekenler

- [02: Proje iskeleti tek komutla açılır](02-proje-iskeleti.md)

## Dikkat

- Uygulama kodunu paylaşmaz; gerçek bir dış servis gibi davranır.

## Kabul kriterleri

- [x] Tek içerik ve kişi başına değişken alır, 202 ve `operationId` döner; yanıtta kişi sonucu bulunmaz
  - `TestSend_AcceptsAndReportsLater`
- [x] Her kişinin sonucunu etiketleriyle birlikte imzalı webhook olarak yollar
  - `TestSend_AcceptsAndReportsLater`
- [x] Kayan 1 saniyelik pencerede kanal başına 100 alıcıyı aşan istek 429 alır; iki kanal birbirini etkilemez
  - `TestSend_LimitsEachChannelPerSecond`, `TestLimit_WindowSlides`
- [x] `Retry-After` hem saniye hem HTTP tarihi olarak döner
  - `TestSend_LimitsEachChannelPerSecond`
- [x] `batch_id` sorgusu kabul edilen kişileri ve durumlarını döner; sorgunun hata vermesi senaryoyla üretilebilir
  - `TestQuery_Pages`
- [x] Sorgu varsayılan 50'şer kişi döner ve sayfalama çalışır
  - `TestQuery_Pages`
- [x] Senaryo sorgunun sayfa boyutunu düşürebilir ve seçilen sayfaya hata verdirebilir
  - `TestQuery_Pages`
- [x] Yeniden başlayan mock, tanımadığı eski batch için boş liste değil 503 döner
  - `TestQuery_UnknownBatches`
- [x] İstek, hata, sorgu ve webhook ortak örnek dosyalarına, imza sabit örneğe uyar; uygulama paketleri import edilmez
  - `TestContract_ExamplesFit`; import kuralı `TestArchitecture_ImportsFollowTheLayers`
- [x] Yeniden denenen webhook yeni zaman damgasıyla imzalanır
  - `TestWebhook_Delivery/email is repeated with a new signature`
- [x] Senaryo varken rastgele hata çıkmaz; `DELETE /admin/scenario` normal davranışa döner
  - `TestScenario_Responses`
- [x] "Kabul et ama yanıt verme" durumu üretilebilir
  - `TestScenario_Responses`
- [x] 400 yanıtı hatalı kişiyi göstererek veya göstermeden üretilebilir
  - `TestScenario_Responses`
- [x] Webhook geç, çift, sırasız veya hiç gelmeyecek şekilde ayarlanabilir
  - `TestWebhook_Delivery`
- [x] Webhook 5xx alınca SMS olayı yeniden yollanmaz, email olayı yollanır
  - `TestWebhook_Delivery`
- [x] Spec §9'daki bütün kişi sonuçları üretilebilir; kalıcı adres hataları aynı adreste hep aynıdır
  - `TestFate_CoversEveryResultAndRepeats`
- [x] Oranlar ayardan gelir; aynı rastgelelik anahtarı aynı sırayı üretir
  - `TestFate_CoversEveryResultAndRepeats`; anahtar `SCC_RANDOM_SEED`
- [x] `/admin` dışarıdan erişilemez
  - `make test-e2e`: `TestWeb_ReachesAPIAndServesPages`; portu `compose.yaml` yayınlamaz

## Comments

- **Rastgele istek hataları** yalnızca 429, 503, 500 ve yanıtsız kabuldür. 400 ve 401 senaryoyla üretilir: ikisi de bizim hatamızı anlatır ve rastgele gelen bir 400 sağlam kampanyanın kanalını iptal ederdi.
