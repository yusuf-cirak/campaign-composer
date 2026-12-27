# Veritabanı ve API'nin ortak JSON biçimi

Type: grilling
Status: resolved

## Question

`RecipientCounts` ve `Brief` gibi `domain` tipleri hem veritabanına hem API'ye aynı JSON ile yazılıyor. Biri değişince öbürü de değişir. Biçimler ayrılmalı mı, ayrılırsa JSON etiketleri nerede durur?

Tablolar ve HTTP API değişmez; yazılan JSON bugünküyle aynı kalmalıdır.

## Answer

API kendi tiplerini kullanır. Veritabanı biçimi `domain` tiplerinin JSON etiketlerinde kalır ve bir testle sabitlenir.

Soru kısmen yanlış kurulmuştu: `RecipientCounts` ve `Brief` API'ye doğrudan gitmez. Doğrudan giden `domain` tipleri `BlockedCount`, `Pause`, `Issue`, `SMSContent` ve `EmailContent`'tir.

**API** (`presentation/httpapi/view.go`)

- Bu beş tipin yerine `blockedResponse`, `waitResponse`, `issueResponse` gelir; `smsResponse` ve `emailResponse` alanlarını kendileri yazar. `Channel`, `ChannelStatus` gibi tek değerli tipler kalır.
- **Neden:** Gömülen `domain` tipine yalnızca içeride kullanılacak bir alan eklenirse tarayıcıya da gider.
- Alanları aynı olan struct'lar `issueResponse(issue)` biçiminde çevrilir. `domain`'e alan eklenince bu satır derlenmez.
- **Deneme:** `view.go` 55 satır arttı, 19 satır azaldı. API sözleşme testleri değişmeden geçti, yani JSON aynı kaldı.

**Veritabanı** (`infrastructure/postgres`)

- `Brief`, `Rule`, `RecipientCounts` ve `EmailContent` doğrudan okunup yazılır. Etiketler `domain`'de durur.
- Tek test bu dört biçimi korur: elle yazılmış JSON bilinmeyen alan reddedilerek okunur, geri yazılır ve aynı JSON beklenir.
- **Neden test gerekir:** Alan adı değişirse eski kayıtlar hata vermeden boş okunur. Denemede üç alanın adı değiştirildi; `postgres` paketinin bugünkü testleri bunu yakalamadı, yeni test `Brief` ve `RecipientCounts` için yakaladı.
- **Elenen seçenek, ayrı veritabanı tipleri:** Aynı korumayı verir, ama dört tipin kopyasını ve çeviri kodunu ister.

**AI yanıtı ve River işi** bugünkü tiplerle kalır. AI şemasıyla tipin uyumunu `TestRuleSchema_FitsEveryExample` zaten sınar.
