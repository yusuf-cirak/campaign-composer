# 06: Kitleyi ve metinleri düzeltme

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5 (Talimatla düzeltme), §8; D8, D10, D11, D40, D48, D54

## Ne yapılacak

Pazarlamacı metni elle değiştirir veya kitle, SMS ve email kartlarına ayrı ayrı talimat yazar. Kanalları açıp kapatır.

## Önce bitmesi gerekenler

- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Talimat, istekle aynı güvenlik kontrollerinden geçer.

## Kabul kriterleri

- [x] Talimat kutusu **Düzenleme iste** ile açılır; kapatılıp açılınca yazılan metin durur (D50)
  - ekran: `an instruction survives closing the box, moving between steps and a 422`
- [x] Elle düzenleme hiçbir AI çağrısı yapmaz ve aynı kurallarla doğrulanır
  - `TestEdit_ManualTextNeedsNoAI`
- [x] Metin talimatı yalnızca ilgili kanalı değiştirir
  - `TestRevise_TextChangesOnlyItsChannel`; ekran: `an instruction rewrites only its own message…`
- [x] Kitle talimatı sayıyı yeniler, metinleri korur ve desteklenmeyen koşul onayını sıfırlar
  - `TestRevise_AudienceKeepsTheTexts`
- [x] Kitle talimatı istenen indirimi değiştirince metinlerin indirim uyarısı da güncellenir
  - `TestRevise_AudienceKeepsTheTexts`
- [x] Kitle talimatı sayıyı 0'dan büyük yapınca eksik içerik üretilir
  - `TestRevise_AudienceThatGainsPeopleGetsItsTexts`
- [x] Kanal anahtarı AI çağrısı yapmaz; eksik metin **Metni üret** ile tek çağrıda üretilir ve var olan metin değişmez
  - `TestEdit_SwitchesNeverCallTheAI`; ekran: `switches do not call the AI; a missing text is written on request`
- [x] Kapatılıp açılan kanalın metni aynen geri gelir
  - `TestEdit_SwitchesNeverCallTheAI`; ekran: `turning a channel off keeps its text…`
- [x] Üretim sürerken kaydetme, talimat, anahtar ve başlatma düğmeleri kapalıdır, nedeni yazar ve yazılan metin korunur
  - ekran: `an instruction rewrites only its own message; others can be typed in but not saved`
- [x] Kaydedilmemiş değişiklik varken başlatma ve o kartın talimatı kapalıdır
  - ekran: `an open edit closes the launch and the instruction of its card`
- [x] Başarısız talimat önceki kural ve metni değiştirmez
  - `TestRevise_FailureChangesNothing`; ekran: `a failed instruction keeps the old text and can be retried`
- [x] Üretim sürerken farklı key 409 alır, aynı key güncel durumu döner; ikisi de AI çağrısı yapmaz
  - `TestRevise_LocksEverythingElse`
- [x] Başka kampanyada veya başka işlemde kullanılmış key 409 `invalid_key` alır
  - `TestRevise_TextChangesOnlyItsChannel`
- [x] Üretim bittikten sonra aynı key kayıtlı sonucu döner, yeni key aynı talimatla bile yeniden üretir
  - `TestRevise_TextChangesOnlyItsChannel`
- [x] Üretim sürerken elle düzenleme ve kanal değişikliği 409 alır
  - `TestRevise_LocksEverythingElse`
- [x] River işi kalmamış üretimin kilidi en geç 2 dakikada açılır; geç gelen sonuç yazılmaz
  - `TestRevise_LocksEverythingElse`, `TestRevise_WorkerOpensAnOrphanedLock`; kontrol dakikada bir çalışır
- [x] Eski `version` ile gelen değişiklik 409 alır; ekran güncel hali gösterir ve yazılan metni silmez. Aynı metin değişmişse iki hal de görünür ve pazarlamacı seçer
  - `TestEdit_ManualTextNeedsNoAI`; ekran: `stale version: …` (iki test)
- [x] Araya giren istek yüzünden satır değişmeyince doğru neden döner ve yazma tekrarlanmaz; `rejected` kampanya `not_editable` alır
  - `TestEdit_LostRaceNamesTheReason`
- [x] Test modunda her karttaki 2 örnek talimat çalışır; örnek dışı talimat 422 alır ve üretim satırı oluşmaz
  - `TestRevise_TestModeKnowsItsInstructions`
- [x] Test modunda örnekten oluşmamış kampanyada AI çağrısı gerektiren istek 422 alır
  - `TestRevise_TestModeKnowsItsInstructions`

## Comments

- İki kanal da kapatılabilir (`channels: []`); ekran bunu zaten yolluyordu. Yalnızca başlatma en az bir açık kanal ister.
