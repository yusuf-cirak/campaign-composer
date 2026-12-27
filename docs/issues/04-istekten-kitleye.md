# 04: İstekten kitle sayısına

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §4, §5, §8; D2, D3, D4, D9, D10, D12, D23, D27, D37, D40, D48, D58, D60

## Ne yapılacak

Pazarlamacı örnek bir istek yazar. Ekranda segment kuralının Türkçe açıklaması, kanallar ve kanal başına kişi sayısı görünür. Test modunda mock LLM ile çalışır.

## Önce bitmesi gerekenler

- [03: 10.000 müşteri ve hazır kitleler](03-seed-ve-katalog.md)
- [23: Ekran yeni API sözleşmesine geçer](23-web-yeni-sozlesme.md)

## Dikkat

- AI üretimi ilk kez burada River işi olarak kurulur: üretim satırı, kilit ve ham yanıtın saklanması. Canlı akış 05'tedir.
- LLM interface'i ve mock hali bu ticket'ta kurulur; gerçek LLM 07'dedir.
- Kuralın Türkçe açıklamasını AI değil backend üretir.

## Kabul kriterleri

- [x] İstanbul örneği beklenen müşterileri seçer; ekrandaki sayı SQL ile hesaplanan sayıya eşittir
  - `TestCreate_IstanbulCountMatchesSQL`, `TestAudience_CountMatchesPlainSQL`
- [x] VE, VEYA, tersleme, `within_days`, `where`, `count` ve `sum` her biri testlidir
  - `TestAudience_RuleSelectsTheRightPeople`
- [x] Aynı olaya ait olmayan iki özellik tek olay gibi eşleşmez
  - `TestAudience_RuleSelectsTheRightPeople` (`two filters need one event`)
- [x] Hiç olayı olmayan müşteri, `count = 0` koşuluna ve terslenmiş koşula uyar
  - `TestAudience_RuleSelectsTheRightPeople` (`nobody did it, …`)
- [x] 10×10'luk en büyük kuralın sayım süresi 10.000 müşteride ölçülür ve [ADR 0001](../adr/0001-davranis-verisi-jsonb.md) ile karşılaştırılır
  - `TestAudience_BiggestRuleIsFastEnough`; ölçüm ADR 0001'de
- [x] Katalog dışı alan, yanlış tip, sınır dışı değer ve boş kural reddedilir
  - `TestRule_ValidateRejectsWhatSQLCannotExpress`
- [x] Değerin içine yazılan SQL parçası parametre olarak kalır ve hiçbir şey çalıştırmaz
  - `TestAudience_RuleSelectsTheRightPeople` (`sql in a value`)
- [x] Geçersiz kuralda tam bir düzeltme çağrısı yapılır, ikincisi yapılmaz
  - `TestCreate_InvalidRuleGetsExactlyOneCorrection`
- [x] Kampanya olmayan istek nedeniyle birlikte reddedilir
  - `TestCreate_EveryExampleWorksInTestMode`; ekran: `a rejected request shows the reason and opens the box with its text`
- [x] Desteklenmeyen koşul ekranda uyarı olarak görünür ve onay ister
  - `TestCreate_UnsupportedConditionWaitsForApproval`; ekran: `texts wait until the unsupported condition is accepted`
- [x] Sayı 0 ise bu açıkça yazılır ve başlatma kapalıdır; yalnızca bir kanal 0 ise ekran o kanalı kapatmayı önerir
  - `TestCreate_EmptyAudienceWritesNoTexts`; ekran: `nobody in the whole audience: …`, `nobody for SMS: the channel must be turned off first`
- [x] Test modunda örnek dışı istek 422 alır, hiçbir satır veya iş oluşmaz; ekran yazılanı korur ve yalnızca örneklerin çalıştığını açıklar
  - `TestCreate_TestModeRefusesOtherPrompts`; ekran: `test mode keeps text that is not an example and explains why`
- [x] Ekrandaki her örnek istek `GET /api/meta` yanıtından gelir ve test modunda çalışır; tıklamak yalnızca kutuyu doldurur
  - `TestCreate_EveryExampleWorksInTestMode`; ekran: `an example fills the box without sending it`
- [x] Farklı kişi sayısı, iki kanaldan da mesaj alacak kişiyi bir kez sayar ve SQL ile hesaplanan sayıya eşittir
  - `TestCreate_IstanbulCountMatchesSQL`, `TestAudience_UniqueLooksOnlyAtSelectedChannels`
- [x] Geçmiş listesinde isteğin başı, tarih ve saat, kanallar ve durum görünür; liste kitle sorgusu çalıştırmaz
  - `TestList_RunsNoAudienceQuery`; ekran: `history is shown newest first and says when it is empty`
- [x] Aynı `Idempotency-Key` ile gelen 20 eşzamanlı istek tek kampanya ve tek AI üretimi oluşturur
  - `TestCreate_TwentyEqualRequestsMakeOneCampaign`
- [x] Kampanyanın ID'si gelen key'dir; UUIDv7 olmayan key reddedilir
  - `TestCreate_ChecksKeyAndLength`
- [x] Üretim sürerken aynı key ile gelen istek 200 ve aynı kampanyayı döner
  - `TestCreate_TwentyEqualRequestsMakeOneCampaign`
- [x] Yanıt ve istek örnekleri iki tarafın testinde de okunur; adı değişen alan testi düşürür (D60)
  - `TestContract_RequestExamples`, `TestContract_ResponseExamples`; web: `contract.test.tsx`
- [x] 2.000 karakterlik istek kabul edilir, 2.001 karakterlik istek 400 alır
  - `TestCreate_ChecksKeyAndLength`
- [x] Başka kimliğin key'i kullanılınca kampanya hakkında bilgi dönmez
  - `TestCampaign_IsHiddenFromOthers`
- [x] Cevabı kaybolan istek aynı key ile tekrarlanınca aynı kampanya açılır
  - `TestCreate_TwentyEqualRequestsMakeOneCampaign`; ekran: `trying again after a lost answer sends the same key`
- [x] Üretim satırı veya River işi yazılamazsa ikisi de oluşmaz
  - `TestCreate_GenerationAndJobAreWrittenTogether`
- [x] `api` üretim sırasında öldürülünce üretim tamamlanır ve ikinci AI çağrısı yapılmaz
  - `TestCrash_KilledAPIDoesNotStopTheGeneration`
- [x] `worker` ham yanıt kaydedildikten sonra öldürülünce sonuç yeni AI çağrısı olmadan yazılır
  - `TestCrash_StoredAnswerIsUsedAgain`
- [x] `worker` AI yazarken öldürülünce AI yalnızca bir kez daha çağrılır; o da yarıda kalırsa üretim `failed` olur
  - `TestCrash_WhileTheAIWritesCostsOneMoreCall`
- [x] Bozuk AI çıktısındaki telefon ve email loglarda, span'lerde ve River'ın hata kaydında bulunmaz (D58)
  - `TestGenerate_PersonalDataNeverLeavesTheAnswer`
- [x] Başka kimliğin kampanyası 404 döner
  - `TestCampaign_IsHiddenFromOthers`

## Comments

- Sıralı düzeltme hakkı `ai_calls.corrected` ile çağrıdan önce saklanır; düzeltme sırasındaki çökme ikinci bir düzeltmeye yol açmaz.
- Negatif sayılar reddedilir: `count >= -1` herkesi seçerdi.
- Koşulların hiçbiri desteklenmiyorsa kampanya herkese dönüşmez, nedeniyle `rejected` olur.
