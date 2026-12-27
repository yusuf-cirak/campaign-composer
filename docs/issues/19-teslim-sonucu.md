# 19: Teslim sonuçları webhook ve kontrol işiyle gelir

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Webhook, Kontrol işi, İptal ve bitiş); D17, D19, D42, D43, D44, D54, D55, D59

## Ne yapılacak

Provider her mesajın sonucunu sonradan bildirir, sayılar buna göre ilerler ve kampanya tamamlanır. Webhook kaybolursa kontrol işi sonucu kendisi sorar.

## Önce bitmesi gerekenler

- [10: Mesajları limite uyarak gönderme](10-gonderim.md)

## Dikkat

- Webhook güvenilmeyen girdidir: imza, boyut ve biçim kontrol edilmeden kaydedilmez.
- Bu ticket `delivered`, `failed` ve `unconfirmed` sonuçlarını kapsar; tekrar denemeler 12'dedir.

## Kabul kriterleri

- [x] Bilinmeyen alan taşıyan webhook işlenir, tekrar eden alan taşıyan reddedilir
  - `TestWebhook_BrokenEventsAreLeftOut`, `TestResults_WebhookIsCheckedBeforeItIsStored`
- [x] Bozuk webhook gövdesindeki telefon ve email loglarda ve span'lerde bulunmaz
  - `TestWebhook_BrokenBodiesLeaveNoAddressBehind`
- [x] Dizideki bozuk tek olay atlanır ve sayılır, diğerleri işlenir
  - `TestWebhook_BrokenEventsAreLeftOut`, `TestResults_WebhookIsCheckedBeforeItIsStored`
- [x] İmzası yanlış veya 5 dakikadan eski webhook 403 alır ve hiçbir şey yazmaz
  - `TestWebhook_SharedExamples`, `TestResults_WebhookIsCheckedBeforeItIsStored`
- [x] Aynı olay 20 kez eşzamanlı gelince tek kez işlenir, sayaç bir kez değişir
  - `TestResults_TwentyCopiesCountOnce`
- [x] Sonuç, kabul kaydımızdan önce gelirse kaybolmaz ve sonradan ezilmez
  - `TestResults_ResultBeforeOurOwnNoteStays`
- [x] Kesin sonuç, geç gelen eski olayla geri alınmaz
  - `TestApplyResults_EveryResultMeetsTheStateItFinds`
- [x] Eski denemeye ait hata yeni denemeyi etkilemez, eski denemeye ait `delivered` geçerli sayılır
  - `TestApplyResults_EveryResultMeetsTheStateItFinds`
- [x] Olay yazılıp worker işlerken öldürülünce sonuç kaybolmaz ve sayaç iki kez artmaz
  - `TestResults_KilledWorkerLosesNothing`
- [x] Hiç webhook gelmeyince kontrol işi sonuçları bulur
  - `TestResults_CheckFindsWhatNoWebhookBrought`
- [x] Süresi dolan gönderim `unconfirmed` olur ve yeniden gönderilmez; sonuç sonradan gelirse güncellenir
  - `TestResults_WithoutAnAnswerNobodyIsJudgedEarly`, `TestChecked_TimesDoubleAndEnd`
- [x] Webhook, gönderim ve kontrol işleri aynı kampanyayı birlikte yazarken deadlock oluşmaz ve sayaçların toplamı satır sayısına eşit kalır
  - `TestResults_EverythingAtOnceNeverDeadlocks`
- [x] SMS kanalı bütün sonuçlar gelince, email kanalı bekleyen gönderim kalmayınca `completed` olur
  - `TestResults_ChannelsEndWhenNothingCanHappenAnyMore`
- [x] Tanınmayan hata kodu gönderimi `unrecognized_error` nedeniyle `failed` yapar; kod logda ve metrikte görünür
  - `TestResults_ChannelsEndWhenNothingCanHappenAnyMore`
- [x] Aynı sonuç webhook'tan ve kontrol işinden gelince tek kez uygulanır
  - `TestResults_SameResultFromBothWaysCountsOnce`
- [x] Tamamlandıktan sonra gelen email sonucu sayıları günceller
  - `TestResults_ChannelsEndWhenNothingCanHappenAnyMore`
- [x] Saniyede 200 olayda webhook yanıt süresi ölçülür ve ticket'a yazılır
  - 2.000 istek, istek başına bir olay, Docker'daki Postgres (2026-12-27): ortanca 1,4 ms, %95 1,9 ms, %99 2,2 ms, en uzun 20 ms
- [x] `webhook_events` telefon, email veya mesaj metni içermez; işlenmiş olaylar 7 gün sonra silinir
  - `TestResults_WebhookIsCheckedBeforeItIsStored`, `TestCleanup_RemovesRowsAfterAWeekAndKeepsCounters`
- [x] Son iki sonuç aynı anda işlenince kanal ve kampanya kapanır; aynı kanalda ve iki ayrı kanalda en az 100 tekrar denenir
  - `TestResults_LastTwoResultsCloseTheCampaign` (`campaigns` kilidi kaldırılınca düşer, 2026-12-27)
- [x] Tur, webhook ve kontrol işi aynı kampanyada aynı anda çalışırken kilitlenme (deadlock) olmaz ve açık kanalda yapılacak iş kalır (spec §12)
  - `TestResults_EverythingAtOnceNeverDeadlocks` ve ortak son kontrol

## Comments

- STOP ve spam şikâyeti eski denemeden gelse de izni kapatır. Gönderim satırı yalnızca kendi denemesinin sonucuyla değişir.
