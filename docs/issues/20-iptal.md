# 20: Gönderimi iptal etme

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Kilitler, İptal ve bitiş), §7, §8; D44, D48, D51, D55

## Ne yapılacak

Pazarlamacı süren gönderimin bir kanalını geri alınamaz biçimde iptal eder. Metni herkeste reddedilen kanalı sistem kendisi iptal eder.

## Önce bitmesi gerekenler

- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)
- [14: Gönderimi canlı izleme](14-canli-takip.md)

## Dikkat

- İptal, provider'a verilmiş mesajı geri almaz; ekran bunu söyler.
- Ekran tarafı [23](23-web-yeni-sozlesme.md)'te sahte API ile bitmiştir; burada gerçek backend'e bağlanır.

## Kabul kriterleri

- [x] İptal edilince kalanlar `skipped` (`cancelled`), kanal `cancelled` olur; diğer kanal ve diğer kampanyalar sürer
  - `TestCancel_StopsOneChannelForGood`
- [x] İki kanal da kapanınca kampanya `completed` olur
  - `TestCancel_AnswersToTheWrongMoment`
- [x] İptal yanıtı döndükten sonra o kanal için yeni batch ayrılmaz
  - `TestCancel_StopsOneChannelForGood`
- [x] Yoldaki istek sırasında iptal edilince sonuçlar yine doğru yazılır
  - `TestCancel_WhileARequestIsOnItsWay` (`accepted`)
- [x] Yoldaki istek 429, 503 veya timeout alırken iptal edilince kimse `pending` kalmaz ve kanal kapanır
  - `TestCancel_WhileARequestIsOnItsWay`
- [x] Kanalda hiç teslim yokken bir batch'in tamamı içerik nedeniyle reddedilince yalnızca o kampanyanın o kanalı iptal edilir
  - `TestCancel_BySystemWhenEverybodyRefusesTheText`
- [x] Kanalda tek bir teslim varsa veya herkes adres hatası aldıysa sistem iptal etmez
  - `TestCancel_NotBySystem`
- [x] Reddedilen batch son batch ise kanal iptal edilmez, `completed` olur
  - `TestCancel_NotBySystem` (`it was the last batch`)
- [x] 100.000 bekleyeni olan kanal iptal edilirken diğer kampanyaların gönderimi durmaz; iptal işi yarıda öldürülünce kaldığı yerden sürer
  - `TestCancel_HugeChannelSurvivesACrashAndBlocksNobody`
- [x] İki sekmeden aynı anda gelen iptal isteklerinin ikisi de güncel durumu döner, kanal bir kez iptal edilir
  - `TestCancel_AnswersToTheWrongMoment`
- [x] Tamamlanmış kanala gelen iptal 409 alır
  - `TestCancel_AnswersToTheWrongMoment`
- [x] **İptal et** onay ister; pencere kaç kişiye gönderilmeyeceğini ve geri alınamayacağını yazar, odak **Vazgeç** düğmesinde başlar
  - `tracking.test.tsx`: "cancelling asks first, starts on cancel and cannot be taken back"
- [x] İptal edilen kanalın nedeni ekranda görünür
  - `tracking.test.tsx`: "a cancelled channel says why…"
- [x] Bir sekmede iptal edilen kanal, diğer görünür sekmede en geç 2 saniyede iptal edilmiş görünür
  - `TestCancel_StopsOneChannelForGood`
- [x] Tarayıcıda 8 kampanya sekmesi açıkken (biri görünür) **İptal et** çalışır (elle denenir, D62)
  - Gerçek tarayıcıda, `docker compose` ortamında gözle bakıldı (2026-12-27): 8 sekme açıkken iptal çalıştı. Otomasyon bütün sekmeleri görünür saydığı için diğer yedisinin gizliliği sayfa içinde taklit edildi
- [x] Başka kimliğin kampanyası iptal edilemez, 404 döner
  - `TestCancel_AnswersToTheWrongMoment`
