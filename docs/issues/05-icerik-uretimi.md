# 05: Metinler ekrana akar

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5, §7; D6, D7, D10, D12, D26, D27, D30, D36, D48, D50, D52, D54

## Ne yapılacak

Kitle hazır olunca SMS ve email metni ekrana akarak yazılır. Email önizlemesi son halindeki gibi görünür. Kurala uymayan metin işaretlenir ve başlatmayı engeller.

## Önce bitmesi gerekenler

- [04: İstekten kitle sayısına](04-istekten-kitleye.md)

## Dikkat

- İçerik çağrısına ham istek değil `brief` gider.
- Structured output büyük parçalarla gelir; akış harf harf olmayabilir. Ekran gelen parçayı küçük adımlarla döker (D50).

## Kabul kriterleri

- [x] Metin üretim bitmeden ekranda görünmeye başlar ve doğrulanana kadar taslak olarak işaretlidir
  - `TestLive_TextArrivesWhileItIsWritten`; ekran: `writing leads to the steps`
- [x] İlk üretimde kitle, SMS ve email aynı ekranda sırayla dolar; yazılan son karakter masaüstünde ve telefonda görünür kalır
  - gerçek tarayıcıda ölçüldü (27 Aralık 2026): 390×844 ve 1440×900'de yazım boyunca alınan 11'er örneğin hepsinde imleç görünür alandaydı
- [x] Sekme üretim sırasında kapatılıp açılınca metin tamamlanmış görünür ve ikinci AI çağrısı yapılmaz
  - `TestLive_TextArrivesWhileItIsWritten`
- [x] Bağlantı koparsa ekran son aldığı parçadan devam eder; metin eksik veya çift olmaz
  - `TestLive_ReconnectingContinuesTheDraft`
- [x] Sayfa üretim sırasında yenilenince metnin başı da görünür
  - `TestLive_ReconnectingContinuesTheDraft`; ekran: `text written before the page opened appears at once`
- [x] `worker` AI yazarken ölünce yarım metin silinir, "Yazım yarıda kaldı, baştan yazılıyor" yazar ve yeni metin akar; ekran o sırada kopuksa dönünce süren yazımı veya son hali gösterir
  - `TestLive_KilledWorkerStartsTheTextAgain`; ekran: `an interrupted text is removed and announced`
- [x] Yeniden bağlanırken 502 gelirse ekran denemeyi sürdürür; hiçbir deneme AI'ı çağırmaz
  - `TestLive_ReconnectingContinuesTheDraft` (AI sayısı); ekran: `reconnects by itself after a 502, where the browser gives up`
- [x] Yanıt Valkey'de tamamlanmış ama Postgres'e yazılmadan `worker` ölmüşse sonuç Valkey'den kurtarılır, AI çağrılmaz
  - `TestCrash_FinishedAnswerIsRecoveredFromValkey`
- [x] Valkey üretim sırasında kapatılınca üretim tamamlanır ve sonuç ekranda görünür
  - `TestLive_WorksWithoutValkey`
- [x] SMS ret metniyle birlikte 160, konu 80 karakterde geçer; bir fazlasında başlatma kapanır
  - `TestCheck_LengthCountsCharacters`; başlatmanın kapanması: `review shows every warning` ve 09
- [x] Sınır testleri Türkçe karakter ve emoji içerir
  - `TestCheck_LengthCountsCharacters`
- [x] SMS veya konuda değişken, gövdede bilinmeyen değişken, `{%`, yanlış indirim yüzdesi ve izinsiz link yakalanır
  - `TestCheck_VariablesAndDiscount`, `TestSMSCheck_Links`
- [x] Kurala uymayan metin saklanır ve kartta nedeniyle görünür; istenenden farklı indirim yalnızca uyarıdır, başlatmayı kapatmaz
  - `TestContent_BrokenTextIsKeptWithItsReasons`, `TestCheck_VariablesAndDiscount`
- [x] Ret metni AI çıktısından bağımsız olarak her iki kanala eklenir ve önizlemede görünür
  - `TestContent_BrokenTextIsKeptWithItsReasons`; ekran: `SMS length includes the opt-out text…`
- [x] Metne veya isme yazılan HTML çalışmaz, metin olarak görünür
  - ekran: `HTML in a message stays text; the variable shows a sample name`
- [x] Desteklenmeyen koşul onaylanmadan veya sayı 0 iken içerik çağrısı yapılmaz
  - `TestCreate_UnsupportedConditionWaitsForApproval`, `TestCreate_EmptyAudienceWritesNoTexts`
- [x] Üretim sırasında çıkıp geri gelen pazarlamacı hazır sonucu görür
  - `TestLive_TextArrivesWhileItIsWritten`
- [x] İçerik üretimi başarısız olunca kampanya `ready` kalır, kitle kartı çalışır ve hata yalnızca metin kartlarında görünür
  - `TestContent_FailureLeavesTheAudienceAndOneRetryOpen`; ekran: `failed texts offer a single retry`
- [x] 0 kişilik kanal için metin üretilmez
  - `TestContent_ChannelWithoutPeopleGetsNoText`
- [x] Başarısız üretimde Tekrar dene butonuna 20 eşzamanlı basış tek iş açar
  - `TestContent_FailureLeavesTheAudienceAndOneRetryOpen`
- [x] `invalid_output` sonrası **Tekrar dene** AI'ı gerçekten çağırır; Valkey'de duran eski yanıt kullanılmaz
  - `TestContent_FailureLeavesTheAudienceAndOneRetryOpen`
- [x] İkinci deneme de başarısız olduktan sonra gelen gecikmiş ilk **Tekrar dene** 409 alır ve AI çağrılmaz
  - `TestContent_FailureLeavesTheAudienceAndOneRetryOpen`
- [x] Başka bir üretimden kalan `Last-Event-ID` ile bağlanan ekran taslağın tamamını alır
  - `TestLive_ReconnectingContinuesTheDraft`
- [x] Üretimin bittiğini söyleyen `state` olayından sonra o üretimin taslağı gelmez
  - `TestLive_TextArrivesWhileItIsWritten`

## Comments

- fasthttp kopan istemciyi yalnızca yazarken fark eder. Kapanan sekme 20 akışlık hakkı tutmasın diye 2 saniyede bir yorum satırı da yollanır; 15 saniyelik `ping` olayı aynen durur (spec §8 güncellendi).
